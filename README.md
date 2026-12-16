# OpticDeck

[![CI](https://github.com/calinrus-dev/opticdeck/actions/workflows/ci.yml/badge.svg)](https://github.com/calinrus-dev/opticdeck/actions/workflows/ci.yml) [![Latest release](https://img.shields.io/github/v/release/calinrus-dev/opticdeck)](https://github.com/calinrus-dev/opticdeck/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Isolated background Linux desktop for AI agents. Native app controls (AT-SPI2)
are exposed as HTML/ARIA over a live noVNC view, a CLI, and a self-contained
local MCP server. Agents click controls by role and name instead of guessing
pixels; opaque regions are flagged for visual inspection.

Each session runs its own X11 display, D-Bus session bus, and Openbox window
manager completely off-screen. Work stays in the background without opening
windows, stealing focus, or leaking app audio over games or video playback.

![OpticDeck viewer: chess board, agent status and desktop controls](docs/images/board-lab.jpg)

## Install and setup

The [prebuilt Linux release (v0.3.0)](https://github.com/calinrus-dev/opticdeck/releases/tag/v0.3.0)
includes [five MCP tools](https://github.com/calinrus-dev/opticdeck/blob/v0.3.0/cmd/semadesk/mcp.go#L72-L110) for an existing session.
Build from `main` with Go 1.25+ and Make for all [12 tools](#features),
including session management, app launch and reports.

Runtime requires TigerVNC with Unix
socket support (`-rfbunixpath`, `-rfbunixmode`, `-rfbport -1`), Openbox,
D-Bus, AT-SPI2, and `xdg-utils`.

```sh
git clone https://github.com/calinrus-dev/opticdeck.git
cd opticdeck
./scripts/install-deps.sh
make install                # CLI in ~/.local/bin + desktop launcher
opticdeck setup             # register MCP + skill in Antigravity, Claude Code, Codex, Cursor, OpenCode
opticdeck kwin install-rules  # optional (KDE Plasma): prevent viewer focus stealing, assign to Dev desktop
```

```sh
opticdeck start             # start background session (no browser window opened)
opticdeck launch -- zenity --entry --title 'Demo' --text 'Your name'
opticdeck wait --match 'OK'
opticdeck tree --compact
opticdeck act --node NODE_ID --action click --expect-name 'OK'
opticdeck report --markdown
opticdeck stop
```

The session URL returned by `start` / `url` contains a token. Keep it out of
screenshots and shared logs.

## Features

- **Toolkit coverage**: GTK3, GTK4 (Cairo renderer + window-relative bounds),
  Qt Widgets, and Electron, with incremental DOM diffs.
- **Full computer-use actions**: `click`, `double_click`, `right_click`,
  `move`/`hover`, `drag`, `scroll`, `set_text`, `type_text`, `press_key`,
  `hold_key`, `shortcut`, `focus`.
- **Stale-observation guards**: `expect_name`, `expect_revision`, and
  pixel-level `expect_frame` before dispatch.
- **Server-side wait & window control**: `wait` for controls/windows/revisions;
  list, focus, maximize, minimize, move, resize, or close virtual windows.
- **Self-contained MCP (12 tools)**: `session_start`, `session_stop`, `status`,
  `launch`, `windows`, `observe`, `wait`, `act`, `capture`, `update_progress`,
  `notify`, `report`.
- **Session reports**: sanitized action/phase timeline, latency stats, JSON
  and Markdown export via CLI, MCP, or viewer modal.
- **Subtle sound cues & DND-aware notifications**: gentle audio chimes on
  `done`, `waiting`, and `error` (PipeWire/PulseAudio or synthesized PCM WAV
  fallback + Web Audio in the viewer); visual popups auto-suppress when KDE
  Plasma / `org.freedesktop.Notifications` reports Do Not Disturb or
  full-screen playback/gaming.
- **KDE/KWin integration**: `opticdeck kwin status|install-rules|uninstall-rules`
  plus automatic Wayland monitor scale detection in `host-view`.
- **Human override**: observer mode, pause, manual takeover, stop.

Full reference: [docs/USAGE.md](docs/USAGE.md).
Toolkit coverage and timings: [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

## Architecture

A Go daemon embeds the browser UI. AT-SPI2 supplies accessibility data; X11
supplies geometry, stacking, input, window management, and clipboard. Virtual
applications run with isolated `HOME`, `XDG_*`, and muted audio (`SDL_AUDIODRIVER=dummy`,
host PipeWire/Pulse env stripped). The browser receives a snapshot (including
recent session history) plus incremental updates. [ADR 0001](docs/adr/0001-architecture.md).

Custom widgets, Wine apps, games, and canvas UIs expose a visual fallback
region plus X11 input. Runs under Wayland or X11 hosts.
[Validation](docs/VALIDATION.md) · [Windows UI Automation companion (experimental)](docs/WINDOWS.md).

## Security

- HTTP/WebSocket bound to `127.0.0.1`, random token required by default.
- RFB over a private `0600` Unix socket; TCP disabled.
- Observer mode and takeover enforced server-side; typed text, keys, and
  clipboard stay out of logs and session reports.
- `--no-token` is for trusted dev environments only.
- Apps keep the Linux user's file, process, and network permissions.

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
