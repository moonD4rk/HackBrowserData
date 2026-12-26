# CLAUDE.md

HackBrowserData is a command-line tool that exports and decrypts the data of Chromium-based browsers, Firefox and Safari on Windows, macOS and Linux.

This project is for security research and defensive purposes only. Do not generate code that could be used for unauthorized access.

## Constraints

- **Go 1.20**, which Windows 7 needs: nothing from Go 1.21 or later (`slices`, `maps`, `cmp`, `log/slog`). `go.mod` keeps `go 1.20`, so run `go mod tidy` with that version.
- **Pinned dependencies**, because later releases need a newer Go: `modernc.org/sqlite` v1.31.1, `golang.org/x/sys` v0.30.0, `golang.org/x/term` below v0.30, `tidwall/gjson` below v1.19.
- **Frozen contract**: flags, output files, `keys.json`, archives and the exit status stay as they are (`rfcs/000-goals.md`). Code under `internal/` may change freely; there is no library API.
- **App-Bound Encryption**: a plain `go build` links a stub. `make build-windows` embeds the payload and needs zig.
- **After a change**, run `go test ./...` and `make lint`, which covers all three systems.

## Code

- **Design**: `rfcs/` holds the decisions and the naming rules. An RFC changes only when a decision does, and code never cites one.
- **Names**: spelled out; `varnamelen` spares only Go's usual short ones. Name a type for what it is, not `Input`, `Output` or `Target`. Start a function with a verb (`findProfiles`), and do not end it in a preposition (`profilesFor`, `profileAt`).
- **Simplicity**: plain code matters more than fewer lines. Add no abstraction whose only gain is less repetition.
- **Errors**: wrap with `fmt.Errorf("context: %w", err)`, and check `err` before using the other results. `_ =` is only for cleanup that nobody can act on, such as closing a handle.
- **Resources**: close in the function that opens, with `defer` right after the error check.
- **Comments**: none by default. When one is needed, one line of at most 120 characters that says why, never what; up to 3 lines only when the reason cannot fit. On a declaration it starts with the name.
- **Logging**: `log.Debugf` for single records, `log.Infof` for progress, `log.Warnf` for the unexpected. Extractors return errors and do not log them.
- **Tests**: real files built with `internal/browser/browsertest` in `t.TempDir()`, never a live browser or a mocked database. A test has to catch a real bug; coverage is not a goal. `HBD_UPDATE_GOLDEN=1 go test ./...` rewrites the goldens in `testdata/`.

## Commits

`<type>(<scope>): <imperative summary>`, at most 64 characters. Types: `feat`, `fix`, `chore`, `refactor`, `docs`, `test`, `ci`, `perf`. A body says why; leave it out when the title is enough.
