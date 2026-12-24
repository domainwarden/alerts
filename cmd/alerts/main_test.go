package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/domainwarden/alerts/internal/sample"
)

// world is a folder with contacts and a server that receives messages.
type world struct {
	t        *testing.T
	dir      string
	srv      *httptest.Server
	broken   bool
	got      []string
	stderr   bytes.Buffer
	contacts string
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: t.TempDir()}
	w.srv = httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if w.broken {
			rw.WriteHeader(http.StatusBadGateway)
			return
		}
		w.got = append(w.got, r.URL.Path+" "+string(body))
	}))
	t.Cleanup(w.srv.Close)
	w.contacts = filepath.Join(w.dir, "contacts.json")
	w.write(`{"maintainer":"BOSS","domains":{"example.org":"TEAM"}}`)
	return w
}

func (w *world) write(contacts string) {
	if err := os.WriteFile(w.contacts, []byte(contacts), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) send(input string, args ...string) (int, string) {
	var out bytes.Buffer
	w.stderr.Reset()
	args = append([]string{"send", "--contacts", w.contacts, "--state", filepath.Join(w.dir, "state.json")}, args...)
	code := run(context.Background(), args, env{
		in: strings.NewReader(input), out: &out, err: &w.stderr, http: w.srv.Client(), now: time.Now,
		getenv: func(name string) string {
			if name == "TEAM" || name == "BOSS" {
				return w.srv.URL + "/" + name
			}
			return ""
		},
	})
	return code, out.String()
}

func TestAFailedMessageArrivesLater(t *testing.T) {
	w := newWorld(t)
	w.broken = true
	if code, out := w.send(string(sample.Results)); code != 2 || !strings.HasPrefix(out, "0 sent, 1 waiting") {
		t.Fatalf("exit %d: %s", code, out)
	}
	w.broken = false
	// The next check finds no change, but the old message must still go out.
	quiet := `[{"domain":"example.org","checked_at":"2026-12-03T08:00:00Z","changes":[]}]`
	if code, out := w.send(quiet); code != 0 || !strings.HasPrefix(out, "1 sent, 0 waiting") {
		t.Fatalf("exit %d: %s%s", code, out, w.stderr.String())
	}
	if len(w.got) != 1 || !strings.HasPrefix(w.got[0], "/TEAM ") || !strings.Contains(w.got[0], "ns1.unknown-host.example") {
		t.Fatalf("got %q", w.got)
	}
	// The first results again: already sent.
	if _, out := w.send(string(sample.Results)); !strings.HasPrefix(out, "0 sent, 0 waiting") {
		t.Fatal(out)
	}
}

func TestAFailedCheckReachesTheMaintainerOnce(t *testing.T) {
	w := newWorld(t)
	for range 3 {
		if code, _ := w.send(""); code != 2 {
			t.Fatalf("exit %d, want 2", code)
		}
	}
	if len(w.got) != 1 || !strings.HasPrefix(w.got[0], "/BOSS ") {
		t.Fatalf("got %q", w.got)
	}
}

func TestPrintChangesNothing(t *testing.T) {
	w := newWorld(t)
	code, out := w.send(string(sample.Results), "--print")
	if code != 0 || !strings.Contains(out, "URGENT: name servers changed") || len(w.got) != 0 {
		t.Fatalf("exit %d, sent %d:\n%s", code, len(w.got), out)
	}
	if _, err := os.Stat(filepath.Join(w.dir, "state.json")); err == nil {
		t.Error("the state was saved")
	}
}

func TestADomainWithoutAContactGoesToTheMaintainer(t *testing.T) {
	w := newWorld(t)
	w.write(`{"maintainer":"BOSS","domains":{}}`)
	w.send(string(sample.Results))
	if len(w.got) != 1 || !strings.HasPrefix(w.got[0], "/BOSS ") {
		t.Fatalf("got %q", w.got)
	}
}

func TestAnAddressInTheContactsFileIsRefusedAndNotShown(t *testing.T) {
	w := newWorld(t)
	w.write(`{"maintainer":"BOSS","domains":{"example.org":"https://hooks.example/secret"}}`)
	code, _ := w.send(string(sample.Results))
	if code != 2 || strings.Contains(w.stderr.String(), "secret") {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
}

func TestWarnsAboutAContactInsideTheDomain(t *testing.T) {
	for address, want := range map[string]bool{
		"https://chat.example.org/x":   true,
		"https://example.org/x":        true,
		"https://notexample.org/x":     false,
		"https://example.org.test.com": false,
	} {
		var stderr bytes.Buffer
		warnIfInside(env{err: &stderr, http: http.DefaultClient, getenv: func(string) string { return address }}, "example.org", "TEAM")
		if got := stderr.Len() > 0; got != want {
			t.Errorf("%s: warned %v", address, got)
		}
	}
}
