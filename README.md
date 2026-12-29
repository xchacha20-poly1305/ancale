# Ancale

Ancale is a native desktop client for Tailscale on **Linux** and **macOS**, written in pure Go (`CGO_ENABLED=0`) with [MyGo](https://github.com/egoist/mygo).

It communicates directly with `tailscaled`'s LocalAPI—without invoking the `tailscale` CLI or depending on any `tailscale.com` Go modules.

## Features

- **Machine & Peer Management**: Inspect this machine and tailnet peers, search by name/IP/FQDN/location, copy Tailscale IPs and FQDNs in one click, and view peer handshake and traffic metrics.
- **Exit Nodes & Routing**: Enable/disable exit nodes (including Mullvad exit nodes), toggle LAN access, advertise exit node or custom CIDR subnet routes, and control Accept DNS / Accept Routes.
- **Taildrop**: Send files or directories to peers, manage incoming files, or enable automatic saving to a chosen folder.
- **Tailscale SSH & SFTP**:
  - Built-in multi-tab SSH terminal powered by `libghostty-vt` with customizable font and color schemes (`System`, `Adwaita Dark`, `Adwaita Light`, `Solarized Dark`, `Nord`).
  - One-click SFTP filesystem mounting for SSH-enabled peers.
- **Accounts & Control Server**: Switch between Tailscale profiles from the sidebar, configure a custom control server URL (such as Headscale), and run built-in network checks.
- **Desktop Integration**: System tray icon and menu (`-hide-window` for background startup), adaptive Light/Dark Solar Amber theme (`System` / `Light` / `Dark`), and localization (`en`, `zh-Hans`, `ja`, `es`, `pt`).

## Requirements

- **Runtime**:
  - A running `tailscaled` daemon. On Linux, grant your user operator access if prompted:
    ```bash
    sudo tailscale set --operator=$USER
    ```
  - **Linux**: GTK 4.14 or newer.
  - **SSH Terminal**: `libghostty-vt.so` (Linux) or `libghostty-vt.dylib` (macOS) available in the library path or bundled alongside the app.
- **Build**:
  - Go **1.27.5** or newer (`CGO_ENABLED=0`).

## Build and Run

Run all commands from the repository root:

```bash
# Build local binary
CGO_ENABLED=0 go build -o ancale ./cmd/ancale

# Launch against the local tailscaled daemon
./ancale

# Print the version and exit
./ancale -version

# Start minimized to the system tray
./ancale -hide-window
```

To build release artifacts for Linux AMD64 and macOS (`arm64` and `amd64`) and verify build constraints (`CGO_ENABLED=0`, no `tailscale.com` dependencies):

```bash
./dist/build.sh
```

A plain `go build` reports `dev`. The build script uses `git describe --tags --always --dirty` by default. Set `VERSION=1.2.3 ./dist/build.sh` to override it. GoReleaser injects the release or snapshot version into `main.version` automatically.

## Testing

### Static checks and unit tests

```bash
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test ./...
(cd e2e && CGO_ENABLED=0 go vet ./...)
ruff check e2e
shellcheck e2e/*.sh dist/build.sh
```

### Linux E2E suite

Ancale includes an isolated Docker/Podman-based Linux E2E harness running Headscale and userspace `tailscaled` nodes (never targeting the host daemon):

```bash
./e2e/run.sh
```

See [e2e/README.md](e2e/README.md) for prerequisites (Docker Engine or rootless Podman socket) and details. Test artifacts and screenshots are saved under `artifacts/e2e/<timestamp>/`.

## Project Structure

```text
cmd/ancale/         Application entry point, UI views, theme, icons, tray, preferences, SSH/terminal, and translations
internal/localapi/  Direct tailscaled LocalAPI client and platform endpoint discovery
internal/netcheck/  Network connectivity probes
internal/taildrop/  Taildrop file send/receive implementation
internal/tailssh/   Tailscale SSH client and session handling
internal/sftpmount/ SFTP filesystem mounting
internal/terminal/  libghostty-vt terminal integration
internal/icon/      Tray and app icon rendering
dist/               Asset generation, desktop metadata, packaging, and build scripts
e2e/                Isolated Linux E2E test harness
```

## Acknowledgements

- Feature scope inspired by [Trayscale](https://github.com/DeedleFake/trayscale) ([`dist/Trayscale-LICENSE`](dist/Trayscale-LICENSE)).
- Terminal emulation powered by [Ghostty](https://ghostty.org/)'s `libghostty-vt` ([`dist/Ghostty-LICENSE`](dist/Ghostty-LICENSE)).

## License

[MIT](./LICENSE)