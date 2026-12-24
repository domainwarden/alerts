package outbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)

func open(t *testing.T, path string) *Box {
	t.Helper()
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFailedMessagesStayAndOthersAreNotSentTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "box.json")
	b := open(t, path)
	for _, id := range []string{"a", "b", "c", "a"} {
		b.Add(Message{ID: id, To: "team", Text: id}, now)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}

	var got []string
	down := errors.New("down")
	sent, err := b.Deliver(context.Background(), func(_ context.Context, m Message) error {
		got = append(got, m.ID)
		if m.ID == "b" {
			return down
		}
		return nil
	})
	if sent != 2 || !errors.Is(err, down) || !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("sent %d, tried %v, err %v", sent, got, err)
	}

	// A new run of the program knows what happened.
	b = open(t, path)
	b.Add(Message{ID: "a", To: "team"}, now)
	if len(b.Waiting) != 1 || b.Waiting[0].ID != "b" {
		t.Fatalf("waiting: %+v", b.Waiting)
	}
}

// If the program is killed while it sends, everything not yet sent is still in
// the file.
func TestStoppedInTheMiddle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "box.json")
	b := open(t, path)
	for _, id := range []string{"a", "b", "c"} {
		b.Add(Message{ID: id}, now)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	b.Deliver(context.Background(), func(_ context.Context, m Message) error {
		if m.ID == "b" {
			if saved := open(t, path); len(saved.Waiting) != 2 || saved.Waiting[0].ID != "b" {
				t.Errorf("on disk while sending b: %+v", saved.Waiting)
			}
		}
		return nil
	})
	if saved := open(t, path); len(saved.Waiting) != 0 {
		t.Errorf("left over: %+v", saved.Waiting)
	}
}

func TestDamagedFileIsNotReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "box.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("a damaged file was accepted")
	}
}
