// Command alerts tells a project that its web address changed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"time"

	"github.com/domainwarden/alerts/internal/channel"
	"github.com/domainwarden/alerts/internal/notes"
	"github.com/domainwarden/alerts/internal/outbox"
	"github.com/domainwarden/alerts/internal/sample"
)

const usage = `alerts tells a project that its web address changed.

Usage:
  domainwarden check --json --list domains.txt | alerts send
  alerts send [--contacts FILE] [--state FILE] [--print] [results.json]
      read results, then send what is new
  alerts send --sample
      print a message for an invented change, offline

Flags go before the file name. Without a file, results are read from standard input.
  --contacts  who is responsible for each domain (default "contacts.json")
  --state     remembers what was sent (default "state.json")
  --print     print the messages, send nothing and remember nothing

Exit codes:
  0  finished
  2  wrong usage, unreadable results, or a message could not be delivered
     (it is kept and tried again next time)
`

// Contacts says which environment variable holds the webhook address of each
// domain. The addresses are secrets, so the file must not contain them.
type Contacts struct {
	// Maintainer hears about failed runs and about domains without a contact.
	Maintainer string            `json:"maintainer"`
	Domains    map[string]string `json:"domains"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], env{os.Stdin, os.Stdout, os.Stderr, os.Getenv, http.DefaultClient, time.Now}))
}

// env is everything outside the program. Tests replace it.
type env struct {
	in       io.Reader
	out, err io.Writer
	getenv   func(string) string
	http     *http.Client
	now      func() time.Time
}

func run(ctx context.Context, args []string, e env) int {
	flags := flag.NewFlagSet("send", flag.ContinueOnError)
	flags.SetOutput(e.err)
	flags.Usage = func() { fmt.Fprint(e.err, usage) }
	contactsFile := flags.String("contacts", "contacts.json", "")
	stateFile := flags.String("state", "state.json", "")
	print := flags.Bool("print", false, "")
	useSample := flags.Bool("sample", false, "")
	if len(args) == 0 || args[0] != "send" {
		flags.Usage()
		return 2
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if flags.NArg() > 1 || *useSample && flags.NArg() > 0 {
		flags.Usage()
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(e.err, err)
		return 2
	}

	contacts := Contacts{Domains: map[string]string{"example.org": "EXAMPLE_ORG_WEBHOOK"}}
	box := &outbox.Box{Known: map[string]time.Time{}, Problems: map[string]bool{}}
	in := e.in
	if *useSample {
		*print = true
		in = bytes.NewReader(sample.Results)
	} else {
		var err error
		if contacts, err = readContacts(*contactsFile); err != nil {
			return fail(err)
		}
		if box, err = outbox.Open(*stateFile); err != nil {
			return fail(err)
		}
		if flags.NArg() == 1 {
			f, err := os.Open(flags.Arg(0))
			if err != nil {
				return fail(err)
			}
			defer f.Close()
			in = f
		}
	}

	code := 0
	results, err := notes.Read(in)
	const failedRun = "|the check itself"
	if err != nil {
		code = fail(err)
		if !box.Problems[failedRun] {
			box.Problems[failedRun] = true
			box.Add(outbox.Message{
				ID:   failedRun + e.now().UTC().Format(time.RFC3339Nano),
				To:   contacts.Maintainer,
				Text: "domainwarden: the last check gave no usable results. No domain is being watched until this is repaired.",
			}, e.now())
		}
	} else {
		delete(box.Problems, failedRun)
	}
	quiet := 0
	for _, r := range results {
		to, ok := contacts.Domains[r.Domain]
		if !ok {
			to = contacts.Maintainer
			fmt.Fprintf(e.err, "%s has no contact, so the maintainer gets its messages\n", r.Domain)
		} else {
			warnIfInside(e, r.Domain, to)
		}
		quiet += notes.Queue(box, r, to, e.now())
	}

	if *print {
		for _, m := range box.Waiting {
			fmt.Fprintf(e.out, "--- to %s\n%s\n", m.To, m.Text)
		}
		fmt.Fprintf(e.out, "--- %d to send, %d too small to send\n", len(box.Waiting), quiet)
		return code
	}
	if err := box.Save(); err != nil {
		return fail(err)
	}
	sent, err := box.Deliver(ctx, func(ctx context.Context, m outbox.Message) error {
		hook, err := webhook(e, m.To)
		if err != nil {
			return err
		}
		return hook.Send(ctx, m.Text)
	})
	fmt.Fprintf(e.out, "%d sent, %d waiting, %d too small to send\n", sent, len(box.Waiting), quiet)
	if err != nil {
		return fail(err)
	}
	return code
}

func webhook(e env, name string) (*channel.Webhook, error) {
	address := e.getenv(name)
	if address == "" {
		return nil, fmt.Errorf("the environment variable %s is not set", name)
	}
	return channel.NewWebhook(address, e.http)
}

// warnIfInside notices a contact that whoever took the domain would control.
func warnIfInside(e env, domain, name string) {
	hook, err := webhook(e, name)
	if err != nil {
		return // reported when a message is sent
	}
	if hook.Host() == domain || strings.HasSuffix(hook.Host(), "."+domain) {
		fmt.Fprintf(e.err, "warning: the contact for %s is inside %s, so an attacker could receive the warning instead\n", domain, domain)
	}
}

var variable = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func readContacts(path string) (Contacts, error) {
	var c Contacts
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	// Do not print a wrong name. It is probably a secret address.
	bad := errors.New(path + ": each contact must be the name of an environment variable, like TEAM_WEBHOOK, not the address itself")
	if !variable.MatchString(c.Maintainer) {
		return c, bad
	}
	for _, name := range c.Domains {
		if !variable.MatchString(name) {
			return c, bad
		}
	}
	return c, nil
}
