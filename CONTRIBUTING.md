# Contributing to HackBrowserData

Writing the code is the cheap part of a change. What this project needs most from outside is what its maintainers cannot produce alone: facts from real systems, and changes that someone has proven on one.

## What Helps Most

In order of value:

1. **A bug report from a system we do not have.** The [bug template](https://github.com/moonD4rk/HackBrowserData/issues/new?template=bug_report.yml) asks for the version, the system and the `-v` output; a report with all three can usually be acted on.
2. **Confirming a fix on your system.** When an issue or a PR touches your OS or browser, build it, run it and say what you saw.
3. **A browser request with the facts.** The [browser template](https://github.com/moonD4rk/HackBrowserData/issues/new?template=browser_request.yml) asks for the engine and the user data directory on each platform.
4. **A code change** that follows the rest of this page.

## Before You Write Code

- A bug fix needs an issue that describes the bug.
- A feature, a new flag or a change to the output needs an issue where a maintainer has agreed to the direction. A PR that arrives before that agreement may be closed unread.
- One PR holds one change.

These are not merged:

- Anything that stops the project building with Go 1.20, which Windows 7 support depends on: a language feature or standard library package from Go 1.21 or later (`log/slog`, `slices`, `maps`, `cmp`), a raised `go` directive in `go.mod`, or a dependency moved past the pins listed in [`CLAUDE.md`](CLAUDE.md).
- A public library API. Code lives under `internal/`, and `cmd/` is its only consumer.
- Refactors and style-only changes that no issue asked for.

## Development

Go 1.20 is the only requirement for most work.

```bash
go build ./cmd/hack-browser-data/
go test ./...
make lint        # golangci-lint v2, one pass per GOOS: each pass skips the other platforms' files
gofumpt -l -w .
goimports -w -local github.com/moond4rk/hackbrowserdata .
```

- The Windows App-Bound Encryption payload is built with zig (`make payload`). A default build links a stub in its place, so work outside it needs no zig.
- [`CLAUDE.md`](CLAUDE.md) holds the code conventions (naming, comments, error handling, tests) for people and coding agents alike. [`rfcs/`](rfcs/README.md) explains the decisions behind the design, and `TestImportsFollowTheLayers` in `cmd/hack-browser-data` lists every package by layer.

## Verification

CI proves that the code builds, passes lint and passes the unit tests. It cannot prove that a change works against a real browser or a real OS secret store, so every PR says how it was verified:

| Change                                                                                              | Evidence in the PR                                                            |
| --------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Parsing a browser file (SQLite, JSON, LevelDB, plist)                                               | A fixture test built with `internal/browser/browsertest`                      |
| Finding profiles, adding a browser or a channel                                                     | `list --detail` output from a real install, with the OS and browser version   |
| Key retrieval or decryption (Keychain, DPAPI, App-Bound Encryption, Secret Service, the XDG portal) | The run summary from the real OS against the real component, with its version |
| Docs, comments, a refactor with no behavior change                                                  | Nothing beyond CI                                                             |

- Say where it ran: your own machine, a VM or a container. A container usually has no desktop session and no keyring unlocked by a login, so it shows that parsing works and seldom that key retrieval does; say how the secret store was set up.
- Use a test profile with made-up data. Paste counts and status lines, never cookie values, passwords or keys.
- If something could not be verified, say so; a maintainer may be able to run it. A PR that reports a check that was not run is closed, and the account may be blocked.

## AI-Assisted Contributions

AI tools are welcome here, and the maintainers use them too. What the project cannot take is output that nobody has verified, because the checking then falls on the reviewer.

- **You are the author.** You have read every line, you can say why each change is there, and you answer review questions yourself. A PR whose author cannot explain it is closed.
- **You verified it.** The Verification section applies in full: you ran it, and the evidence in the PR comes from that run.
- **Every statement is yours.** A tool may draft the description, but each claim in it is something you checked. Name the tool you used; one line is enough.
- **No unattended agents.** An issue, PR or comment that no person read before it was posted is closed without review.

The maintainers hold their own PRs to the same rules.

## Pull Requests

- Branch from `main` and target it.
- The title follows Conventional Commits, `<type>(<scope>): <summary>`, in at most 64 characters, for example `fix(chromium): read cookies from the Network directory`. The PR is squash-merged under it. Types: `feat`, `fix`, `chore`, `refactor`, `docs`, `test`, `ci`, `perf`.
- Fill in the PR template. Reviewers read its Verification section first.
- CI waits for a maintainer's approval on a first contribution.
- Opening a PR does not guarantee a merge, and a PR that skips this page is closed without a detailed review.

## Questions

Ask with the [question template](https://github.com/moonD4rk/HackBrowserData/issues/new?template=question.yml), where the answer helps the next person too. Questions sent by email are redirected there.
