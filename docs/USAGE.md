# Usage

## Sessions

Use the same `--state-dir` with each command to keep multiple sessions.
OpticDeck assigns a free X11 display and, by default, a free HTTP port.

```sh
session_dir=$(mktemp -d)
opticdeck start --state-dir "$session_dir" --width 1280 --height 800 --port 0
opticdeck launch --state-dir "$session_dir" -- xterm
opticdeck stop --state-dir "$session_dir"
```

Apps start with temporary home and XDG directories. To open or save a host
file, pass an absolute path. Save work outside those directories before
stopping the session.

## Semantic controls

`opticdeck tree --compact` prints the controls available to an agent. Filter
with `--match` (name or role) and `--limit`. Compact output omits field values
and only includes geometry for regions that need visual inspection.

Toolkits:

- GTK and Qt use the session's own AT-SPI2 bus.
- `opticdeck launch --toolkit qt -- APP` enables private D-Bus discovery on
  older Qt versions.
- `opticdeck launch --toolkit electron -- APP` enables renderer accessibility
  and forces X11 for Electron apps that accept Chromium flags.

See [BENCHMARKS.md](BENCHMARKS.md) for verified controls, timings and output
sizes per toolkit.

Agent loop:

1. Read the DOM / accessibility tree of the session URL, or run `opticdeck tree`.
2. Find the control by role, accessible name and state. The DOM also exposes
   `data-node-id`, `data-actions` and `data-shortcut`.
3. Act. OpticDeck uses AT-SPI2 actions when supported and X11 input otherwise.
4. Read the new state (`--fresh` forces a rescan). Inspect pixels when a region
   has `data-vision-fallback="true"` or the result is visual.

```sh
opticdeck tree --fresh --compact --match e4
opticdeck act --node NODE_ID --action click --expect-name 'e4 empty'
opticdeck act --node NODE_ID --action set_text --text 'Hello, 世界'
opticdeck act --action shortcut --key Ctrl+s
opticdeck act --action press_key --key Return
opticdeck act --action hold_key --key Right --duration-ms 320
opticdeck act --action right_click --x 240 --y 180
```

Also supported: `double_click`, `focus`. Coordinates are native framebuffer
pixels. Prefer `set_text` for Unicode.

### Stale-observation guards

- `--expect-name` / `--expect-revision N`: if the target changed, the server
  returns `stale_observation` and dispatches nothing. Re-read and retarget.
- A canvas can change without a semantic revision bump. For pixel-only
  targets, take one cropped capture and pass its `expect_frame` string with
  the coordinate action. OpticDeck compares the sampled pixels before
  dispatch. Use a tight crop to avoid unrelated changes.

## MCP

```sh
opticdeck start
codex mcp add opticdeck -- "$HOME/.local/bin/opticdeck" mcp
```

Tools: `status`, `observe`, `act`, `capture`, `update_progress`. The server
uses the default session; append `--state-dir DIR` to select another.
`capture` returns one frame for static detail or up to nine frames in one
image for motion. Crops use native coordinates and include origin, tile size
and sample times so image positions map back to the desktop.

Progress label shown in the viewer:

```sh
opticdeck agent-status --phase working --label 'Checking the export'
```

Phases: `idle`, `working`, `waiting`, `done`, `error`.

## Agent skill

[SKILL.md](../SKILL.md) works with any MCP client, browser automation or shell.

```sh
install -Dm644 SKILL.md ~/.codex/skills/opticdeck/SKILL.md   # Codex
install -Dm644 SKILL.md ~/.claude/skills/opticdeck/SKILL.md  # Claude Code
```

## Human control

The noVNC view opens in observer mode. **Hitboxes** shows the controls an
agent can inspect. The activity log records actions and results, never typed
text, keys or clipboard values.

| Control | Shortcut / CLI | Effect |
|---|---|---|
| Pause agent | `Alt+Shift+P`, `opticdeck pause` / `resume` | Apps keep running; agent input blocked |
| Take control | — | Manual mouse/keyboard; pauses agent actions and launches |
| Stop session | `Alt+Shift+Esc`, `opticdeck stop` | Closes the virtual desktop |
| Outline app | — | Highlights one app's controls |
| Capture contact sheet | — | Six frames, 220 ms apart, one numbered JPEG |

Only the current owner can send manual input or use the session clipboard.
`opticdeck hotkeys` registers global pause/stop shortcuts through the desktop's
Global Shortcuts portal. `./scripts/browser.sh URL` opens a dedicated Chromium
profile with reduced background throttling. `opticdeck url` reprints the
session URL (e.g. for the Codex built-in browser).

Fixtures for time-based captures: [chess](../benchmarks/chess/),
[keyboard game](../benchmarks/arcade/).

## Host view (real desktop)

| Mode | Command | Requires |
|---|---|---|
| Wayland, read-only | `opticdeck host-view` | TigerVNC `w0vncserver`, desktop sharing portal |
| Wayland, with input | `opticdeck host-view --allow-input` | Same; choose **Share with input** |
| X11 | `opticdeck host-view --x11` | TigerVNC `x0vncserver`; approval per connection |

Host views bind to loopback, show pixels only (no semantic overlay) and allow
one controlling browser. If clicks are offset on a scaled KDE/GNOME display,
pass the monitor scale, e.g. `--monitor-scale 3` for 300%
([TigerVNC#2052](https://github.com/TigerVNC/tigervnc/issues/2052)).

## RustDesk inside a session

Install [RustDesk](https://rustdesk.com/docs/en/client/) or place its AppImage
at `${XDG_DATA_HOME:-$HOME/.local/share}/opticdeck/RustDesk.AppImage`, then:

```sh
opticdeck rustdesk
opticdeck open
```

The remote view is pixels plus RustDesk input. The RustDesk Flutter window was
tested as a visual region.
