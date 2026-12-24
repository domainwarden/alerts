// Package notes decides which changes deserve a message and writes the text.
package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/domainwarden/alerts/internal/channel"
	"github.com/domainwarden/alerts/internal/outbox"
)

// Result is one domain, as "domainwarden check --json" prints it.
type Result struct {
	Domain    string    `json:"domain"`
	CheckedAt time.Time `json:"checked_at"`
	Changes   []Change  `json:"changes"`
}

// Change is one difference. The level comes from domainwarden and is never
// changed here, so that both always say the same.
type Change struct {
	Kind   string   `json:"kind"`
	Level  string   `json:"level"`
	Old    []string `json:"old"`
	New    []string `json:"new"`
	Reason string   `json:"reason"`
}

// Read reads the output of domainwarden. No results at all is an error: it
// means that the check did not run, and silence would look like good news.
func Read(r io.Reader) ([]Result, error) {
	var results []Result
	if err := json.NewDecoder(io.LimitReader(r, 64<<20)).Decode(&results); err != nil {
		return nil, fmt.Errorf("these are not results from domainwarden check --json: %w", err)
	}
	if len(results) == 0 {
		return nil, errors.New("there are no results")
	}
	for _, res := range results {
		if res.Domain == "" || res.CheckedAt.IsZero() {
			return nil, errors.New("a result has no domain or no time")
		}
		for _, c := range res.Changes {
			switch c.Level {
			case "urgent", "notice", "quiet", "could not check":
			default:
				return nil, fmt.Errorf("unknown level %q; is this program older than domainwarden?", c.Level)
			}
		}
	}
	return results, nil
}

// Queue adds a message for a result if there is something to say, and returns
// how many changes were too small for a message.
func Queue(box *outbox.Box, r Result, to string, now time.Time) (quiet int) {
	var lines []string
	urgent := false
	failing := map[string]bool{}
	for _, c := range r.Changes {
		switch c.Level {
		case "quiet":
			quiet++
		case "could not check":
			key := r.Domain + "|" + c.Kind
			failing[key] = true
			if !box.Problems[key] {
				lines = append(lines, fmt.Sprintf("COULD NOT CHECK: %s\n  %s\n  This is not a change, but nobody is watching it at the moment.", channel.Clean(c.Kind), channel.Clean(c.Reason)))
			}
		default:
			urgent = urgent || c.Level == "urgent"
			lines = append(lines, fmt.Sprintf("%s: %s changed\n  before: %s\n  now:    %s\n  why it matters: %s",
				strings.ToUpper(c.Level), channel.Clean(c.Kind), list(c.Old), list(c.New), channel.Clean(c.Reason)))
		}
	}
	for key := range box.Problems {
		if strings.HasPrefix(key, r.Domain+"|") && !failing[key] {
			delete(box.Problems, key)
		}
	}
	for key := range failing {
		box.Problems[key] = true
	}
	if len(lines) == 0 {
		return quiet
	}

	end := "If you expected this, there is nothing to do."
	if urgent {
		end = "Did you or your team do this? If not, sign in at your domain registrar now, from its own app or a saved bookmark, and check who can change your records."
	}
	when := r.CheckedAt.UTC().Format("2006-01-02 15:04 UTC")
	box.Add(outbox.Message{
		ID:   r.Domain + "|" + r.CheckedAt.UTC().Format(time.RFC3339Nano),
		To:   to,
		Text: fmt.Sprintf("domainwarden: %s, checked %s\n\n%s\n\n%s", channel.Clean(r.Domain), when, strings.Join(lines, "\n\n"), end),
	}, now)
	return quiet
}

func list(values []string) string {
	if len(values) == 0 {
		return "nothing"
	}
	const most = 6
	out := make([]string, 0, most+1)
	for i, v := range values {
		if i == most {
			out = append(out, fmt.Sprintf("and %d more", len(values)-most))
			break
		}
		out = append(out, channel.Clean(v))
	}
	return strings.Join(out, ", ")
}
