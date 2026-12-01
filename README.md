# OpticDeck

[![CI](https://github.com/calinrus-dev/opticdeck/actions/workflows/ci.yml/badge.svg)](https://github.com/calinrus-dev/opticdeck/actions/workflows/ci.yml)

Virtual Linux desktop for AI agents. Native app controls (AT-SPI2) are exposed
as HTML/ARIA over a live noVNC view, a CLI and a local MCP server. Agents find
a button by name instead of guessing pixels; regions without accessibility data
are flagged for visual inspection.

Each session has its own X11 display, D-Bus bus and window manager. It keeps
running when the browser closes, and its input never reaches your real desktop.

![OpticDeck viewer: chess board, agent status and desktop controls](docs/images/board-lab.jpg)

## Install and run

Build: Go 1.25+, Make. Runtime: TigerVNC with Unix socket support
(`-rfbunixpath`, `-rfbunixmode`, `-rfbport -1`), Openbox, D-Bus, AT-SPI2,
`xdg-utils`. The installer handles Debian/Ubuntu, Arch and Fedora.

```sh
git clone https://github.com/calinrus-dev/opticdeck.git
cd opticdeck
./scripts/install-deps.sh
make install          # CLI in ~/.local/bin + desktop launcher
```

```sh
opticdeck open        # start or reuse the default session and open the viewer
opticdeck start       # or: start and print the URL
opticdeck launch -- zenity --entry --title 'OpticDeck demo' --text 'Your name'
opticdeck tree --compact
opticdeck act --node NODE_ID --action click --expect-name 'OK'
opticdeck stop
```

The session URL contains a token. Keep it out of screenshots and logs.

## Features

- **Semantic tree** for GTK, Qt Widgets and Electron, with incremental updates.
- **Actions** via AT-SPI2 or X11 input: click, set_text, shortcut, hold_key, …
- **Stale-observation guards**: name, revision and pixel-frame checks before
  dispatch.
- **Timed captures**: up to nine frames per image for motion.
- **MCP** (`opticdeck mcp`): `status`, `observe`, `act`, `capture`,
  `update_progress`.
- **Human override**: observer mode, pause, take control, stop.
- **Host view** of your real Wayland/X11 desktop (pixels only).

Full reference: [docs/USAGE.md](docs/USAGE.md).
Toolkit coverage and timings: [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

## Architecture

A Go daemon embeds the browser UI. AT-SPI2 supplies accessibility data; X11
supplies geometry, stacking, input and clipboard. The browser receives a
snapshot plus incremental updates; one scale transform keeps the overlay
aligned with the noVNC canvas. [ADR 0001](docs/adr/0001-architecture.md).

Custom widgets, Wine apps, games and canvas UIs may only expose a visual
region plus X11 input. Runs under Wayland or X11 hosts.
[Validation](docs/VALIDATION.md) · [Windows UI Automation companion (experimental)](docs/WINDOWS.md).

## Security

- HTTP/WebSocket bound to `127.0.0.1`, random token required by default.
- RFB over a private Unix socket; TCP disabled.
- Observer mode and takeover enforced server-side.
- `--no-token` is for trusted dev environments only.
- Apps keep the Linux user's file, process and network permissions.

See [SECURITY.md](SECURITY.md).

## Develop

```sh
make build test race vet smoke
npm ci && make frontend-test   # Chromium at /usr/bin/chromium or $CHROMIUM_EXECUTABLE
```

`race` needs a C compiler; `smoke` needs `gtk-builder-tool` and `xmessage`.
[Contributing](CONTRIBUTING.md) · [Repository layout](docs/REPOSITORY.md)

Formerly SemaDesk; `semadesk` remains a CLI alias.
[MIT](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
