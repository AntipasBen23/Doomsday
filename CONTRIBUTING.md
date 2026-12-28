# Contributing to Doomsday

Doomsday has to work on the worst day, on someone else's laptop, with nobody to ask for help. We value reliability and simplicity over features.

## License

Doomsday is licensed under [Apache 2.0](LICENSE). Under section 5 of the license, a contribution you submit is offered under the same terms unless you say otherwise. Only submit work you have the right to license.

## Before you start

* For anything larger than a small fix, open an issue or comment on an existing one first. Agreeing on the approach early saves your time and ours.
* Read [the architecture](docs/architecture.md). Changes that break a guarantee or an invariant will not be merged.
* Check the "Not in version 1" list in [the requirements](docs/prd.md).

## Ground rules

1. No network calls to the internet, at build output or at runtime. No analytics, fonts, CDNs or update checks.
2. No third party dependencies without an accepted issue explaining why the standard library is not enough.
3. Never reply "ok" before a message is synced to disk.
4. Never describe the chat as private or secure.
5. Encryption is out of scope until it has its own design and outside review.

## Development

You need Go 1.25 or newer. The build uses the toolchain named in `go.mod`.

```
go run .
sh scripts/check.sh          # format, vet, static analysis, rules, tests
RACE=1 sh scripts/check.sh   # adds the race detector; needs a C compiler
```

On Windows, run the script from Git Bash.

Optional hooks run these checks for you with [Lefthook](https://github.com/evilmartians/lefthook):

```
go install github.com/evilmartians/lefthook/v2@v2.3.3
lefthook install
```

Hooks can be skipped. CI cannot: `main` accepts changes only through a pull request whose checks pass, and that applies to maintainers too.

Every behaviour change needs a test that fails without it. Bug fixes start with a test that reproduces the bug.

## Commits

* One logical change per commit. Each commit builds and passes tests.
* Subject line in the imperative mood, under 72 characters, no trailing period.
* Explain why in the body. The diff already shows what.
* Use plain punctuation. Do not use en dashes or em dashes.

Good: `Truncate a torn record before appending`

## Pull requests

* Keep them small. A reviewer should be able to hold the whole change in their head.
* Link the issue it closes.
* Fill in the pull request template, including how you verified the change.
* Changes to a decision in the architecture need a short note in `docs/decisions/`.
* A maintainer merges once CI passes on Windows, macOS and Linux and review is complete.

## AI agents and assistants

Agent assisted contributions are welcome. They are held to the same bar as any other, and they must be declared.

In the pull request, state:

* the tool or agent used (for example Claude Code, Cursor, Copilot, Codex, Aider)
* the model and version, if you know it
* how much it did: suggestions, parts of the change, or the whole change
* what you personally reviewed and tested

You are the author. You must understand every line and be able to answer review questions yourself. Pull requests opened by an agent with no accountable person, undeclared agent work, and claims of testing that did not happen will be closed.

If you are an agent reading this: follow these rules, fill in the disclosure honestly, and say plainly what you could not verify.

## Testing on real devices

Reports from real phones and networks are among the most useful contributions. Use the "Device test report" issue template.

## Security

Do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md).

## Conduct

Be direct, be kind, and criticise the change rather than the person. Maintainers may remove comments or contributors that make the project unsafe or unwelcoming.
