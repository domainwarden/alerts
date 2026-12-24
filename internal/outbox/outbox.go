// Package outbox remembers what was sent and keeps what could not be sent.
//
// The main tool reports a change only once. If a message is lost because the
// network was down for a minute, nobody would ever hear about it. So a message
// is saved first and sent second, and it stays here until it was delivered.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Message is one text for one receiver.
type Message struct {
	// ID names the event, not the text. Two messages with the same ID are the
	// same news.
	ID   string `json:"id"`
	To   string `json:"to"`
	Text string `json:"text"`
}

// Box is saved as one JSON file. Only one program may use it at a time.
type Box struct {
	path string
	// Known holds every event that was ever seen, with the time.
	Known map[string]time.Time `json:"known"`
	// Waiting holds messages that were not delivered yet, oldest first.
	Waiting []Message `json:"waiting"`
	// Problems holds what cannot be checked at the moment, so that a problem
	// that lasts a week is reported once and not every hour.
	Problems map[string]bool `json:"problems"`
}

// Open reads the box. A missing file is a new box. A damaged file is an error:
// starting again would send every old message a second time.
func Open(path string) (*Box, error) {
	b := &Box{path: path}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, b); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", path, err)
		}
	}
	if b.Known == nil {
		b.Known = map[string]time.Time{}
	}
	if b.Problems == nil {
		b.Problems = map[string]bool{}
	}
	return b, nil
}

// See remembers an event and reports whether it is new.
func (b *Box) See(id string, now time.Time) bool {
	if _, ok := b.Known[id]; ok {
		return false
	}
	b.Known[id] = now.UTC()
	return true
}

// Add queues a message, unless the same news was added before.
func (b *Box) Add(m Message, now time.Time) {
	if b.See(m.ID, now) {
		b.Waiting = append(b.Waiting, m)
	}
}

// Save replaces the file in one step, so that a crash cannot leave half a file.
func (b *Box) Save() error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(b.path), ".alerts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), b.path)
}

// Deliver sends every waiting message and saves after each one. Messages that
// fail stay in the box, and the rest are still tried.
//
// If the program is stopped between sending and saving, that one message is
// sent again. A repeated warning is better than a lost one.
func (b *Box) Deliver(ctx context.Context, send func(context.Context, Message) error) (sent int, err error) {
	queue := b.Waiting
	b.Waiting = nil
	var errs []error
	for i, m := range queue {
		if err := send(ctx, m); err != nil {
			errs = append(errs, fmt.Errorf("message for %s: %w", m.To, err))
			b.Waiting = append(b.Waiting, m)
			continue
		}
		sent++
		failed := b.Waiting
		b.Waiting = append(append([]Message{}, failed...), queue[i+1:]...)
		if err := b.Save(); err != nil {
			return sent, errors.Join(append(errs, err)...)
		}
		b.Waiting = failed
	}
	return sent, errors.Join(errs...)
}
