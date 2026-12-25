# domainwarden alerts

**Tells a Stellar project quickly when its own web address changes.**

[![CI](https://github.com/domainwarden/alerts/actions/workflows/ci.yml/badge.svg)](https://github.com/domainwarden/alerts/actions/workflows/ci.yml) [![Malware check](https://github.com/domainwarden/alerts/actions/workflows/malware.yml/badge.svg)](https://github.com/domainwarden/alerts/actions/workflows/malware.yml) ![Status](https://img.shields.io/badge/status-early%20version-yellow.svg) [![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

> **Status:** the program works with one kind of channel, a webhook in Slack's format. Projects cannot answer yet. The main project is [domainwarden/domainwarden](https://github.com/domainwarden/domainwarden).

## Why this exists

If an address is hijacked, every minute counts. The person who can say "that was not us" is somebody in the project, so the message must reach them fast and through a channel the attacker does not control.

## Try it

You need [Go](https://go.dev/dl/) 1.25 or newer. This prints a message for an invented change and sends nothing:

```bash
git clone https://github.com/domainwarden/alerts
cd alerts
go run ./cmd/alerts send --sample
```

```text
--- to EXAMPLE_ORG_WEBHOOK
domainwarden: example.org, checked 2026-12-02 08:00 UTC

URGENT: name servers changed
  before: ns1.example-host.net, ns2.example-host.net
  now:    ns1.unknown-host.example, ns2.unknown-host.example
  why it matters: whoever controls the name servers controls the whole address
...
```

## Send real messages

1. Create an incoming webhook in Slack or Mattermost.
2. Copy `contacts.example.json` to `contacts.json`. For each domain, write the **name** of an environment variable, not the webhook address itself. The address is a secret.
3. Set the variable, then run both programs on a schedule:

```bash
export EXAMPLE_ORG_WEBHOOK=...    # the secret address
domainwarden check --json --list domains.txt | alerts send
```

Add `--print` to see the messages without sending them. The text format is Slack's. We have tested it against a local test server, not yet against Slack itself.

## What it does

A small program that takes changes from [domainwarden](https://github.com/domainwarden/domainwarden) and sends them to the contact each project chose.

| Level | Example | What happens |
|---|---|---|
| Urgent | Name servers changed | Sent at once. Repeating it until somebody answers is planned |
| Notice | An account in `stellar.toml` changed | Sent at once |
| Quiet | One of several server addresses changed | Counted, not sent. A weekly summary is planned |
| Could not check | The site did not answer | Sent once when it starts, and again only after it worked in between |

## The plan for answers

Today the program only sends. Later, a project should be able to answer:

```mermaid
sequenceDiagram
    participant D as domainwarden
    participant A as alerts
    participant P as Project contact
    D->>A: name servers changed
    A->>P: old value, new value, time
    alt project expected it
        P->>A: this was us
        A-->>D: accept the new value
    else project did not
        P->>A: not us
        A->>P: steps to take now
    end
```

## Decisions and why

- **At least one channel outside the watched address.** If `example.org` is hijacked, mail to `security@example.org` may go to the attacker. The program warns when a contact is inside the watched address.
- **Levels decide the noise.** People turn off a tool that cries wolf.
- **Saved first, sent second.** domainwarden reports a change only once. If the network is down at that moment, the message waits in `state.json` and goes out next time.
- **A failed check is news.** If the check gives no results, the maintainer hears about it, because silence would look like good news.
- **An answer needs proof.** An attacker must not be able to reply "this was us". How to prove it is the first question to settle.

## What works and what does not

| Works | Not yet |
|---|---|
| A message for every urgent change and notice | Repeating an urgent message |
| One channel: a webhook in Slack's format | Discord, Telegram and email |
| Never the same news twice, and nothing lost when sending fails | Answers |
| A warning when a contact is inside the watched address | A weekly summary of quiet changes |

Do not run two copies with the same `state.json` at the same time.

## Project structure

```text
cmd/alerts/          command line and contacts
internal/notes/      which changes deserve a message, and the text
internal/outbox/     remembers what was sent and keeps what was not
internal/channel/    one file per channel
internal/sample/     invented results, the same as domainwarden's own sample
```

The level of a change comes from domainwarden. This program never changes it.

## Tests

```bash
go vet ./...
go test -race ./...
```

The tests use a local test server. They never contact Slack. GitHub also checks that the sample here equals the sample of the main tool.

## Roadmap

| Stage | Work |
|---|---|
| 1 (done) | Printed messages and the first channel |
| 2 | Repeated urgent messages |
| 3 | Answers that can be proved |
| 4 | More channels and weekly summaries |

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) first. In short: pick an open issue, say you are taking it, keep the pull request to that one issue, and include a test.

We plan to apply to the [Stellar Wave on Drips](https://www.drips.network/wave/stellar), where contributors earn points for finished issues. **This repository is not listed there yet.** Until it is, contributions are welcome but earn no Drips points.

## Security

Please do not open a public issue about a security problem. [SECURITY.md](SECURITY.md) explains what to do.

## Related projects

This is one of six open-source projects that help people check whether the Stellar software they depend on is safe. Each one works alone.

| Project | Problem it looks at |
|---|---|
| [impostorwatch](https://github.com/impostorwatch/impostorwatch) | Fake packages that imitate official ones |
| [auditmatch](https://github.com/auditmatch/auditmatch) | Audited code that changed after the audit |
| [forkready](https://github.com/forkready/forkready) | Apps that break when the network upgrades |
| [ledgersentry](https://github.com/ledgersentry/ledgersentry) | Ledger data that no longer adds up |
| [contractcontact](https://github.com/contractcontact/contractcontact) | Contracts with no way to reach their owner |

## License

[Apache License 2.0](LICENSE)
