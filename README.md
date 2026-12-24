# domainwarden alerts

**Tells a Stellar project quickly when its own web address changes.**

![Status](https://img.shields.io/badge/status-planned-lightgrey.svg) [![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

> **Status:** planned. There is no code or data here yet. Work starts when the main tool can list changes between two snapshots. The main project is [domainwarden/domainwarden](https://github.com/domainwarden/domainwarden).

## Why this exists

If an address is hijacked, every minute counts. The person who can say "that was not us" is somebody in the project, so the message must reach them fast and through a channel the attacker does not control.

## What we are building

A small program that takes changes from [domainwarden](https://github.com/domainwarden/domainwarden) and sends them to the contact each project chose.

| Level | Example | What happens |
|---|---|---|
| Urgent | Name servers changed | Sent at once, and repeated until somebody answers |
| Notice | An account in `stellar.toml` changed | Sent at once |
| Quiet | A certificate was renewed as usual | Saved for a weekly summary |

## How it fits together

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

- **At least one channel outside the watched address.** If `example.org` is hijacked, mail to `security@example.org` may go to the attacker. The program will warn a project that chooses only such an address.
- **Levels decide the noise.** People turn off a tool that cries wolf.
- **An answer needs proof.** An attacker must not be able to reply "this was us". How to prove it is the first question to settle.

## First version

It is finished when all of these are true:

- [ ] It reads saved changes and gives each one a level.
- [ ] It can print the message instead of sending it.
- [ ] One channel works, through a web request.
- [ ] It warns when the only contact is inside the watched address.
- [ ] The same change is not sent twice, except for urgent repeats.

Planned layout:

```text
cmd/alerts/          command line
internal/levels/     how urgent is this change?
internal/channels/   one file per channel
testdata/            saved changes
```

Planned language: Go, to match the main tool.

## Roadmap

| Stage | Work |
|---|---|
| 1 | Levels and printed messages |
| 2 | First channel |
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
