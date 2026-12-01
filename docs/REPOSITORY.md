# Repository layout

| Path | Purpose |
| --- | --- |
| [`cmd/semadesk`](../cmd/semadesk) | CLI, daemon supervisor, guardian, MCP server, KWin CLI, and multi-platform setup |
| [`internal/session`](../internal/session) | Virtual X11 session, D-Bus, Openbox, isolated env, and app launching |
| [`internal/desktop`](../internal/desktop) | X11 window geometry/management, XTest input (click/drag/scroll/keys), framebuffer sampling, clipboard |
| [`internal/semantic`](../internal/semantic) | AT-SPI2 extraction (GTK3, GTK4, Qt, Electron), occlusion reconciliation, and actions |
| [`internal/kwin`](../internal/kwin) | Read-only KDE/KWin status, monitor scale detection, DND/fullscreen check, opt-in focus rules |
| [`internal/notify`](../internal/notify) | Subtle host audio chimes (PipeWire/Pulse/PCM WAV) and DND-aware desktop notifications |
| [`internal/model`](../internal/model) | Shared JSON types for nodes, actions, windows, reports, and preferences |
| [`internal/server`](../internal/server) | HTTP and WebSockets, takeover, wait, window API, session reports, and RFB proxy |
| [`internal/web`](../internal/web) | Embedded browser UI (activity, reports, Web Audio cues) and vendored noVNC |
| [`scripts`](../scripts) | Dependency install, browser launcher, smoke tests, and asset updates |
| [`packaging`](../packaging) | Linux application launcher and icon |
| [`tests`](../tests) | GTK fixtures and desktop and browser integration tests |
| [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | Linux build and test workflow |

`make build` creates `bin/opticdeck` (with `bin/semadesk` symlink). Session
state, temporary app profiles, and local test dependencies do not belong in
source or release archives. Keep [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)
and associated licenses with both source and binary distributions.
