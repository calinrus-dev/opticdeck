# Usage

## Sessions

Use the same `--state-dir` with each command to keep multiple isolated
sessions. OpticDeck assigns a free X11 display and, by default, a free HTTP
port. Sessions run completely off-screen; nothing opens on your real desktop
unless you run `opticdeck open`.

```sh
session_dir=$(mktemp -d)
opticdeck start --state-dir "$session_dir" --width 1280 --height 800 --port 0
opticdeck launch --state-dir "$session_dir" -- xterm
opticdeck stop --state-dir "$session_dir"
```

Audio cues and desktop popups are enabled by default for `done`, `waiting`,
and `error` phase transitions. Disable them per session with `--no-sound` or
`--no-notify` (or `OPTICDECK_SOUND=off`, `OPTICDECK_NOTIFY=off`). Pass
`--sound-in-fullscreen` if you want subtle chimes even when the host desktop
is in Do Not Disturb / fullscreen mode.

Apps start with temporary home and XDG directories and stripped host audio
variables (`SDL_AUDIODRIVER=dummy`) so background agent apps never blast sound
over your music, videos, or games. To open or save a host file, pass an
absolute path.

## Multi-platform agent setup

`opticdeck setup` detects installed AI coding agents and registers the local
MCP server and `SKILL.md` (creating `.opticdeck.bak` backups before editing):

```sh
opticdeck setup --list                  # inspect detected clients
opticdeck setup                         # configure Antigravity, Claude Code, Codex, Cursor, OpenCode
opticdeck setup --client antigravity    # configure one client only
opticdeck setup --print-config          # print generic mcpServers JSON for VS Code/Zed/Windsurf
opticdeck setup --kwin-rules            # also install KDE/KWin no-focus-stealing viewer rules
```

## Semantic controls, wait, and windows

`opticdeck tree --compact` prints actionable controls and visual fallback
regions. Filter with `--match` (name or role) and `--limit`.

Toolkits:

- **GTK3, GTK4, and Qt** discover the isolated AT-SPI2 bus automatically via
  `DBUS_SESSION_BUS_ADDRESS` and the X11 `AT_SPI_BUS` root property. GTK4 uses
  `GTK_A11Y=atspi`, `GSK_RENDERER=cairo` (avoids software Vulkan/GL stalls in
  Xvnc), and window-relative coordinate translation.
- `opticdeck launch --toolkit electron -- APP` adds `--ozone-platform=x11` and
  `--force-renderer-accessibility`.

See [BENCHMARKS.md](docs/BENCHMARKS.md) for verified controls, timings, and
output sizes per toolkit.

Server-side wait avoids busy polling loops:

```sh
opticdeck wait --match 'Apply changes' --timeout-ms 5000
opticdeck wait --gone 'Loading' --timeout-ms 10000
opticdeck wait --window 'Export' --min-revision 5
```

Virtual window management:

```sh
opticdeck windows
opticdeck window --id 10485764 --action maximize
opticdeck window --id 10485764 --action move --x 100 --y 80 --width 900 --height 600
opticdeck window --id 10485764 --action close
```

## Actions

```sh
opticdeck act --node NODE_ID --action click --expect-name 'Save'
opticdeck act --node NODE_ID --action set_text --text 'Hello, 世界'
opticdeck act --action type_text --text 'ls -la'
opticdeck act --action move --x 300 --y 200
opticdeck act --action drag --x 200 --y 200 --to-x 500 --to-y 200 --steps 12
opticdeck act --action scroll --x 400 --y 300 --scroll-y 4
opticdeck act --action shortcut --key Ctrl+s
opticdeck act --action press_key --key Return
opticdeck act --action hold_key --key Right --duration-ms 320
opticdeck act --action right_click --x 240 --y 180
```

Also supported: `double_click`, `hover` (alias for `move`), and `focus`.
Coordinates are native framebuffer pixels. Prefer `set_text` for Unicode; use
`type_text` for terminals, games, or canvases that ignore `Ctrl+V`.

### Stale-observation guards

- `--expect-name` / `--expect-revision N`: if the target changed, the server
  returns `stale_observation` and dispatches nothing.
- For pixel-only targets, take a single cropped capture and pass its
  `expect_frame` string with the coordinate action.

## MCP server

Run `opticdeck setup` or register `"$HOME/.local/bin/opticdeck" mcp` manually.
Append `--state-dir DIR` to target a non-default session.

| Tool | Purpose |
|---|---|
| `status` | Session state, pause/control, summary metrics (`running: false` if stopped) |
| `session_start` | Start or reuse the isolated background desktop |
| `session_stop` | Stop the session and return the final summary report |
| `launch` | Launch a GUI app inside the virtual desktop (`auto`/`qt`/`electron`) |
| `windows` | List or control virtual windows (`focus`, `close`, `maximize`, `minimize`, `restore`, `move`, `resize`) |
| `observe` | Compact semantic control list with `--match` / `--limit` / `fresh` |
| `wait` | Wait server-side for `match`, `gone`, `window`, or `min_revision` |
| `act` | Click, hover, drag, scroll, set_text, type_text, keys, shortcuts, focus |
| `capture` | 1 frame (with `expect_frame`) or up to 9-frame contact sheet |
| `update_progress` | Set phase (`idle`, `working`, `waiting`, `done`, `error`) + label |
| `notify` | Emit subtle sound cue and/or DND-aware desktop notification |
| `report` | Structured session report in JSON or Markdown |

## Reports, sound cues, and notifications

Every action, launch, capture, phase transition, and notification is recorded
in an in-memory ring buffer (up to 500 entries) without storing typed text,
keys, or clipboard contents.

```sh
opticdeck report --markdown
opticdeck notify --kind waiting --title '2FA required' --body 'Approve sign-in in the viewer'
opticdeck agent-status --phase done --label 'Export verified'
```

- **Sound cues**: uses freedesktop/KDE theme sounds via `pw-play` / `paplay`,
  falling back to an in-memory synthesized PCM WAV chime. Distinct gentle
  chimes for `done`, `waiting`, `error`, and `info`.
- **Fullscreen / Do Not Disturb protection**: checks
  `org.freedesktop.Notifications.Inhibited` on the host bus. While a game or
  fullscreen video is active (or DND is enabled), visual popups are suppressed
  automatically so OpticDeck never pulls you out of fullscreen.
- **Viewer**: late-joining viewers receive recent history and summary metrics
  on connect. Use the **Sound cues** toggle or the **Report** modal to inspect,
  copy, or download the Markdown report.

## KDE / KWin integration

```sh
opticdeck kwin status
opticdeck kwin install-rules --desktop auto   # never steals focus; prefers Dev/Work desktop
opticdeck kwin uninstall-rules
```

- `install-rules` adds a single rule (`fsplevel=4` extreme focus-stealing
  prevention, optional virtual desktop placement) to `~/.config/kwinrulesrc`
  without modifying any other rules (creating `.opticdeck.bak`), then calls
  `org.kde.KWin.reconfigure`.
- `opticdeck open --background` attempts to launch the viewer without stealing
  focus (`kstart --iconify` when available).

## Human control

| Control | Shortcut / CLI | Effect |
|---|---|---|
| Pause agent | `Alt+Shift+P`, `opticdeck pause` / `resume` | Apps keep running; agent input blocked |
| Take control | — | Manual mouse/keyboard; pauses agent actions and launches |
| Stop session | `Alt+Shift+Esc`, `opticdeck stop` | Closes the virtual desktop |
| Outline app | — | Highlights one app's controls |
| Capture contact sheet | — | Six frames, 220 ms apart, one numbered JPEG |
| Report | — | Inspect, copy, or download Markdown session report |
| Sound cues | — | Toggle viewer + daemon audio chimes |

`opticdeck hotkeys` registers global pause/stop shortcuts through the desktop's
Global Shortcuts portal. `./scripts/browser.sh URL` opens a dedicated Chromium
profile with reduced background throttling.

Fixtures for time-based captures: [chess](../benchmarks/chess/),
[keyboard game](../benchmarks/arcade/).

## Host view (real desktop)

| Mode | Command | Requires |
|---|---|---|
| Wayland, read-only | `opticdeck host-view` | TigerVNC `w0vncserver`, desktop sharing portal |
| Wayland, with input | `opticdeck host-view --allow-input` | Same; choose **Share with input** |
| X11 | `opticdeck host-view --x11` | TigerVNC `x0vncserver`; approval per connection |

On KDE/KWin Wayland, `--monitor-scale` defaults to `0` (auto-detected from the
active monitor via KWin + `kscreen-doctor`). Pass an explicit `--monitor-scale`
(e.g. `1` or `3`) to override.
([TigerVNC#2052](https://github.com/TigerVNC/tigervnc/issues/2052)).

## RustDesk inside a session

Install [RustDesk](https://rustdesk.com/docs/en/client/) or place its AppImage
at `${XDG_DATA_HOME:-$HOME/.local/share}/opticdeck/RustDesk.AppImage`, then
run `opticdeck rustdesk` and `opticdeck open`.
