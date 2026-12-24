// Package channel delivers a text. Each file is one way to do it.
package channel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Webhook posts {"text": "..."} to a secret address, the form that Slack and
// Mattermost accept.
type Webhook struct {
	url  *url.URL
	http *http.Client
}

// NewWebhook checks the address. Its errors never contain the address, because
// whoever knows it can send messages.
func NewWebhook(address string, client *http.Client) (*Webhook, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return nil, errors.New("the webhook address must be an https:// link")
	}
	c := *client
	c.Timeout = 20 * time.Second
	// A redirect could carry the message to somebody else.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Webhook{url: u, http: &c}, nil
}

// Host is the name of the server that receives the messages.
func (w *Webhook) Host() string { return strings.ToLower(w.url.Hostname()) }

// Send posts one message.
func (w *Webhook) Send(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]string{"text": escape.Replace(text)})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url.String(), bytes.NewReader(body))
	if err != nil {
		return errors.New("the webhook address cannot be used")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := w.http.Do(req)
	if err != nil {
		// url.Error prints the whole address, so keep only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s could not be reached: %w", w.Host(), err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s answered %s", w.Host(), res.Status)
	}
	return nil
}

// Slack gives <...> a meaning, for example a link with a false name or a
// message to everybody.
var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

const maxLength = 200

// Clean makes a value from the outside safe to put in one line of a message.
// The values come from places that an attacker may control.
func Clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxLength {
		s = string(r[:maxLength]) + "..."
	}
	return s
}
