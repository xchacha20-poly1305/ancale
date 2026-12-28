# Repository Guidelines

## Project Structure

Ancale is a native mygo desktop client for Linux and macOS. Keep first-phase features within the Trayscale v0.22.0 scope.

- `cmd/ancale/` contains the entry point, window, tray, preferences, and translations.
- `internal/localapi/` handles daemon requests and platform-specific endpoint discovery. Keep network probes in `internal/netcheck/` and file transfers in `internal/taildrop/`.
- `internal/icon/` draws icons. `dist/` contains asset generation, desktop metadata, packaging scripts, and the Trayscale license.
- `e2e/` contains the Linux test harness. Generated builds and test evidence belong in `artifacts/`.

## Build and Development

Use Go 1.27.5 or newer. Linux requires GTK 4.14 or newer. Run commands from the repository root.

- `CGO_ENABLED=0 go build -o ancale ./cmd/ancale` builds the local executable.
- `./ancale` launches the app against the system daemon. Use the isolated harness for testing.
- `CGO_ENABLED=0 go vet ./...` checks Go packages.
- `./dist/build.sh` builds Linux AMD64 and both macOS architectures, then checks dependencies and build flags.

## Coding Style and Architecture

Format Go with `gofmt` and use tabs for indentation. Use short lowercase package names and platform suffixes such as `endpoint_darwin.go`. Run `ruff check e2e` and `shellcheck e2e/*.sh dist/build.sh` for scripts.

Keep CGO disabled. Implement LocalAPI requests directly. Never invoke the Tailscale CLI or introduce a direct or transitive `tailscale.com` dependency. Prefer structured parsing over regex unless the match is simple or the API requires it.

## Testing Guidelines

Run `./e2e/run.sh` with a local Docker engine. The separate `e2e/` Go module pulls the test images and runs Headscale v0.29.9 in the container. Run `(cd e2e && CGO_ENABLED=0 go vet ./...)` for the runner. See `e2e/README.md` for prerequisites. Never run the inner scripts directly or target the host daemon.

Exercise realistic failure cases, such as switching accounts during a transfer. Extend `drive.py` or `tray.py`, name screenshots by scenario, and retain reproducible evidence under `artifacts/e2e/<timestamp>/`. If isolation testing is essential, document failure cases before implementation. Report macOS cross-compilation separately from runtime coverage.

