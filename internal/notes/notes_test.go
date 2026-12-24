package notes

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/domainwarden/alerts/internal/outbox"
)

var day = time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)

func box(t *testing.T) *outbox.Box {
	t.Helper()
	b, err := outbox.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func result(hour int, changes ...Change) Result {
	return Result{Domain: "example.org", CheckedAt: day.Add(time.Duration(hour) * time.Hour), Changes: changes}
}

func TestQueue(t *testing.T) {
	urgent := Change{Kind: "name servers", Level: "urgent", Old: []string{"a"}, New: []string{"b\nFAKE LINE"}, Reason: "why"}
	b := box(t)
	Queue(b, result(0, urgent), "TEAM", day)
	Queue(b, result(0, urgent), "TEAM", day) // the same file again
	if len(b.Waiting) != 1 {
		t.Fatalf("%d messages, want 1", len(b.Waiting))
	}
	text := b.Waiting[0].Text
	for _, want := range []string{"URGENT: name servers changed", "before: a", "now:    b?FAKE LINE", "Did you or your team do this?"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	// We do not know what happened, so we must not say it.
	if strings.Contains(strings.ToLower(text), "hack") {
		t.Errorf("too strong:\n%s", text)
	}
	// The same change on another day is new: somebody may have changed it back.
	Queue(b, result(24, urgent), "TEAM", day)
	if len(b.Waiting) != 2 {
		t.Errorf("%d messages, want 2", len(b.Waiting))
	}
}

func TestQuietAndNothing(t *testing.T) {
	b := box(t)
	if n := Queue(b, result(0, Change{Level: "quiet"}), "TEAM", day); n != 1 || len(b.Waiting) != 0 {
		t.Errorf("quiet %d, waiting %d", n, len(b.Waiting))
	}
	Queue(b, result(1), "TEAM", day)
	if len(b.Waiting) != 0 {
		t.Errorf("a message about nothing: %+v", b.Waiting)
	}
}

func TestAProblemIsReportedOnceUntilItIsOver(t *testing.T) {
	failed := Change{Kind: "stellar.toml", Level: "could not check", Reason: "503"}
	b := box(t)
	for hour, step := range []struct {
		changes []Change
		want    int
	}{
		{[]Change{failed}, 1}, {[]Change{failed}, 1}, {nil, 1}, {[]Change{failed}, 2},
	} {
		Queue(b, result(hour, step.changes...), "TEAM", day)
		if len(b.Waiting) != step.want {
			t.Fatalf("hour %d: %d messages, want %d", hour, len(b.Waiting), step.want)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	for name, in := range map[string]string{
		"nothing":       "",
		"empty list":    "[]",
		"null":          "null",
		"no domain":     `[{"checked_at":"2026-12-25T08:00:00Z"}]`,
		"no time":       `[{"domain":"example.org"}]`,
		"unknown level": `[{"domain":"example.org","checked_at":"2026-12-25T08:00:00Z","changes":[{"level":"severe"}]}]`,
	} {
		if _, err := Read(strings.NewReader(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
