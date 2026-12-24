package channel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSend(t *testing.T) {
	var got map[string]string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	w, err := NewWebhook(srv.URL+"/secret", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Send(context.Background(), "a <!channel> & b"); err != nil {
		t.Fatal(err)
	}
	if got["text"] != "a &lt;!channel&gt; &amp; b" {
		t.Errorf("got %q", got["text"])
	}
}

func TestErrorsDoNotShowTheAddress(t *testing.T) {
	moved := false
	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { moved = true }))
	defer target.Close()
	srv := httptest.NewTLSServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	w, err := NewWebhook(srv.URL+"/secret", srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	err = w.Send(context.Background(), "x")
	if err == nil || moved {
		t.Errorf("a redirect was followed or accepted: %v", err)
	}
	srv.Close()
	down := w.Send(context.Background(), "x")
	if down == nil {
		t.Fatal("no error although the server is down")
	}
	_, bad := NewWebhook("http://example.org/secret", http.DefaultClient)
	_, worse := NewWebhook("https://exa mple.org/secret", http.DefaultClient)
	for _, err := range []error{err, down, bad, worse} {
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("missing error, or it shows the address: %v", err)
		}
	}
}

func TestClean(t *testing.T) {
	if got := Clean("a\nb\u202ec"); got != "a?b?c" {
		t.Errorf("got %q", got)
	}
	if got := Clean(strings.Repeat("é", 500)); len([]rune(got)) != maxLength+3 {
		t.Errorf("length %d", len([]rune(got)))
	}
}
