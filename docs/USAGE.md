# Operating a Vassago desktop

[First session](../README.md#first-session) · [Watch an agent](#watch-an-agent) · [Connect a client](#connect-a-client) · [MCP tools](#mcp-tools) · [Action guards](#check-the-target-before-sending-input) · [Troubleshooting](#troubleshooting)

These examples use the Linux build from `main`. After `make build`, substitute `./bin/vassago` for `vassago` or run `make install` and add `~/.local/bin` to your `PATH`.

## Watch an agent

If the agent already has a default session, open it with `vassago open`. This opens a browser on **your desktop** and starts a session if needed. If the agent uses a custom `--state-dir`, pass the same directory to `open`. A separate session will show a different desktop.

For a short exercise with no agent connected, run this from the repository root with `gtk-builder-tool` installed. Keep the same shell for the commands below.

```sh
demo=$(mktemp -d)
vassago start --state-dir "$demo" --no-sound --no-notify >/dev/null
vassago open --state-dir "$demo" >/dev/null
vassago agent-status --state-dir "$demo" --phase working --label 'Inspecting the GTK fixture'
vassago launch --state-dir "$demo" -- gtk-builder-tool preview "$PWD/tests/fixture.ui"
vassago wait --state-dir "$demo" --match 'Comprobación'
```

Check for `"satisfied":true`. In the browser, click the checkbox **Comprobación** using the semantic overlay. The checkbox should change and a click should appear under **Activity**. Compare three views of the same session.

| What you want to know | Where to look |
| --- | --- |
| What is the agent trying to do? | **Agent status** shows its latest self-reported phase and public label. A `done` phase alone cannot verify the result. |
| What did Vassago receive? | **Activity** shows events in session order. Filter by **Failures**, **Actions**, **App launches**, **Windows**, **Captures**, **Control changes** or source. Clear **Follow latest** to read an older event while the desktop keeps running. |
| Did the app change? | Read the live screen or inspect the control again. **Show hitboxes** draws the current semantic regions. **Outline app** highlights the selected window’s controls. |

Use **Locate** on a row with coordinates or bounds to briefly outline the recorded location on the current desktop. Looking up an event sends no input. A window may have moved since the action. Scrolling up turns off **Follow latest**. Check it again to jump to the newest visible event. **Latest event** stays visible independently of the filter.

**API only** includes CLI and MCP requests. **Viewer only** includes browser actions and requests marked as coming from the viewer. These labels help distinguish input paths. They cannot identify a person or a specific agent.

### Intervene

| Control | Effect |
| --- | --- |
| **Pause agent** / **Resume agent** or `Alt+Shift+P` | Toggle the pause without enabling direct keyboard or pointer input. The CLI equivalents are `vassago pause` and `vassago resume`. |
| **Take control** | Give this tab exclusive direct mouse, keyboard and session clipboard access. The agent stays paused during takeover. |
| **Return control to agent** | Release manual control and let the agent continue. |
| **Stop session** or `Alt+Shift+Esc` | Open the stop confirmation in the viewer. `vassago stop` shuts down directly. Save work and export the report first. |

Pause blocks new input actions, app launches and window operations. Already running apps continue, and the screen and controls remain observable. You can take control while paused. A different tab cannot resume while someone owns the session. If the controlling tab disconnects, Vassago revokes the lease and keeps the agent paused. Reconnect and choose **Resume agent** or **Take control** when ready.

Shortcuts work in the focused viewer. Run `vassago hotkeys` for system-wide bindings on desktops that support the Global Shortcuts portal. Install the desktop entry first, approve the shortcuts and leave the process running. The CLI needs an authenticated session.

### Review and export

Use **Report** to copy or download Markdown for up to 500 events. To see the checkbox state and the session report for the demo, run these before stopping it.

```sh
vassago tree --state-dir "$demo" --compact --fresh --match 'Comprobación'
vassago report --state-dir "$demo" --markdown
vassago report --state-dir "$demo" --limit 500
vassago stop --state-dir "$demo"
```

- The daemon retains the latest **500 events** in memory. A tab shows up to **200**. A new connection, a reconnect and the default CLI or MCP report each return up to **100**. `report --limit N` accepts 1–500. Stopping the desktop discards the history. Export early for longer runs.
- The summary counts recognized action requests, including rejected attempts. Its stale count is a subset of failures. Average action time includes target validation after the request acquires its turn. App launches and captures have separate counters.
- Review events by `seq` within one session. If the viewer warns that events were missed, open **Report** while those entries are still in memory. Tree `revision` tracks changes in the UI independently. See the [wire format](adr/0001-architecture.md#activity-and-recovery).
- Input text, key values and clipboard contents stay out of activity entries. Reports can include app names, window titles, selected control labels, notification titles and progress labels. Inspect exports before sharing. The timeline covers recorded Vassago requests and control changes. It cannot reconstruct arbitrary app behavior, file writes or raw keystrokes during manual takeover.

## Sessions

`vassago start` starts the daemon without opening the viewer. Each session gets its own X11 display, Openbox, D-Bus session, accessibility bus and temporary app profiles. Default geometry is 1280 × 800. `--port 0` selects a free loopback port.

```sh
state=$(mktemp -d)
vassago start --state-dir "$state" --width 1440 --height 900 --port 0 >/dev/null
vassago status --state-dir "$state"
vassago launch --state-dir "$state" -- xterm
vassago windows --state-dir "$state"
vassago stop --state-dir "$state"
```

Use a different private directory for each concurrent session. Pass `--state-dir` after the subcommand every time, including to `mcp`. Omit it everywhere for the default session. The default retains the historical `semadesk` directory under a private `XDG_RUNTIME_DIR`, with a per-user fallback under the temporary directory. `start` and `url` can print credentials. Keep that output and the state file private. The daemon log and lock file may remain after shutdown.

Apps get a temporary home and XDG directories. Pass absolute paths to read an authorized file or save work beyond shutdown. The launcher clears host PulseAudio and PipeWire settings and selects SDL dummy audio. Apps retain your Linux user permissions and may use their own audio paths. See [trust boundaries](../SECURITY.md).

## Connect a client

The MCP server uses local standard input and output. It reads the selected session's private state file and requires authentication. A connected client can launch processes as your Linux user.

```sh
vassago setup --list
vassago setup --client claude --dry-run
vassago setup --client claude
vassago setup --print-config
```

| Client | `--client` value | Configuration | Installs the [skill](../SKILL.md) when available |
| --- | --- | --- | --- |
| Antigravity | `antigravity` | `~/.gemini/config/mcp_config.json` | Yes |
| Claude Code | `claude` | `~/.claude.json` | Yes |
| Codex | `codex` | `~/.codex/config.toml` | Yes |
| Cursor | `cursor` | `~/.cursor/mcp.json` | No |
| OpenCode | `opencode` | `~/.config/opencode/opencode.json` | No |

Without `--client`, setup targets detected clients. An explicit client can create a new configuration. Setup tries to keep the first pre-existing client configuration in a sibling `.vassago.bak` file. Back up any local skill edits separately. Review the selected `binary`, each client's status and any `note` in the output. Use `--skill-file /absolute/path/to/SKILL.md` to select a trusted copy. Reload your client after a change.

For manual setup, use the absolute path to the executable as the command and `mcp` as its sole argument. For a separate instance, use `["mcp", "--state-dir", "/absolute/private/directory"]`. `setup --print-config` prints a generic `mcpServers` JSON snippet. Adapt it to the client format and keep credentials out of the config.

### Upgrade an existing setup

1. Save work and export any reports you need. Stop your old session when ready. An already running daemon keeps its original code and bundled viewer until restarted.
2. Run `make install` from the new checkout. `vassago`, `opticdeck` and `semadesk` point to the same build. Check `command -v opticdeck` and `vassago version` if an earlier installation appears first on `PATH`.
3. Preview `vassago setup --client codex --dry-run` or the equivalent for your client. Fresh registrations use `vassago`. Setup preserves existing `opticdeck` or `vassago` server definitions, including their command paths. Update a stale custom command in the client itself. Keep a single registration per intended session.
4. Scripts that previously read a viewer URL from `status` should use `vassago url` only when a credential is needed. The current `status` reports `running` and omits the viewer URL.
5. Restart the MCP server through the client. Check its tools for `session_start`, `wait` and `report`. The [OpticDeck v0.3.0 archive](https://github.com/calinrus-dev/vassago/releases/tag/v0.3.0) retains the original filenames and five-tool interface.

## MCP tools

The [stdio implementation](../cmd/vassago/mcp.go) exposes 12 tools on `main`. Begin with `status`, start a session if needed and check `control.paused` before sending input. Leave a pre-existing session running unless its owner asks you to stop it.

| Tool | Typical arguments | Result or next step |
| --- | --- | --- |
| `status` | `{}` | Check `running`, control, latest phase, summary and preferences. |
| `session_start` | `{"width":1280,"height":800,"sound":false,"notify":false}` | Start or reuse a desktop. Options apply at creation. |
| `launch` | `{"argv":["xterm"]}` | Launch an app and wait for its UI separately. |
| `windows` | `{"action":"list"}` | Read window IDs, then pass a numeric `window` and operation to manage one. |
| `wait` | `{"match":"Save","timeout_ms":5000}` | Check `satisfied`. Conditions can include `gone`, `window` and `min_revision`. |
| `observe` | `{"match":"Save","limit":10,"fresh":true}` | Read compact controls, matched count, pause state and revision. |
| `act` | `{"node":"ID","action":"click","expect_name":"Save"}` | Use a current ID. Verify the effect with a fresh observation. |
| `capture` | `{"frames":1,"x":100,"y":50,"width":400,"height":300}` | Return a JPEG and a guard for the selected area. |
| `update_progress` | `{"phase":"working","label":"Checking the export"}` | Show a public label in the viewer. |
| `notify` | `{"kind":"waiting","title":"Manual review needed"}` | Request human attention. Inspect delivery flags. |
| `report` | `{"format":"markdown","limit":200}` | Read the timeline and summary. Default format is JSON. |
| `session_stop` | `{}` | Stop the session. Returns a final report with up to 50 entries when available. |

## Observe controls and windows

The remaining CLI examples target an already running default session. Replace app names, IDs and coordinates with values from that session.

```sh
vassago launch --toolkit qt -- /absolute/path/to/app
vassago wait --window 'Export' --match 'Apply changes' --timeout-ms 5000
vassago tree --compact --fresh --match 'Apply changes' --limit 10
vassago windows
vassago window --id 10485764 --action move_resize --x 100 --y 80 --width 900 --height 600
```

- `--toolkit auto` uses the session environment. GTK 4 uses the Cairo renderer. The `qt` preset lets Qt rediscover the private accessibility bus. `electron` adds `--ozone-platform=x11` and `--force-renderer-accessibility`. Use `auto` to supply your own flags.
- `wait` combines all supplied conditions. Use `--gone 'Loading'` for disappearance or `--min-revision N` for a semantic change. Timeouts range from 50 to 30,000 ms, default 5,000. A successful request can return `"satisfied":false` on timeout. Check it before acting.
- `tree --compact` includes selected actionable roles and visual fallback regions. `--match` is a case-insensitive substring of role or name. `--limit` defaults to 20 and accepts 1–100. The `matched` count includes matches beyond that limit. `wait` examines the full tree, so a label can match even when compact output omits it.
- `tree --fresh` asks the server to scan again. The full tree includes hierarchy, values where available, bounds and a snapshot of recent activity. Compact requests omit history.
- Window operations are `focus`, `close`, `maximize`, `minimize`, `restore`, `move`, `resize` and `move_resize`. Verify with `windows` after the window manager processes a request.

## Check the target before sending input

| Guard | Use it when | What the daemon checks |
| --- | --- | --- |
| `--expect-name` / `expect_name` | A control has a meaningful name | The node still exists and the exact name matches, including an empty string. |
| `--expect-revision` / `expect_revision` | Changes elsewhere in the UI also matter | A new scan still has the observed tree revision. |
| `--expect-frame` / `expect_frame` | Only pixels identify the target | The input point lies in the captured crop and its sampled pixels still match. |

On `stale_observation`, Vassago rejects the guarded input. Read the new tree or take another single-frame capture and confirm the intended target again. After a timeout or a native action error, first check whether the app already performed the operation. A repeated click can toggle a checkbox back or submit a form twice.

```sh
vassago act --node NODE_ID --action click --expect-name 'Save'
vassago act --node NODE_ID --action set_text --text 'Hello, 世界'
vassago act --node NODE_ID --action focus
vassago act --action type_text --text 'example'
vassago act --action press_key --key Return
vassago act --action hold_key --key Right --duration-ms 320
vassago act --action shortcut --key Ctrl+s
vassago act --action move --x 300 --y 200
vassago act --action drag --x 200 --y 200 --to-x 500 --to-y 200 --steps 12
vassago act --action scroll --x 400 --y 300 --scroll-y 4
```

`double_click`, `right_click` and `hover` (an alias for `move`) also accept coordinates. Positive scroll steps move right or down, with up to 20 steps per axis in either direction. A drag uses 10 steps by default and caps at 60. `hold_key` takes 100–2,000 ms.

Use `set_text` for Unicode. It replaces the field through AT-SPI2 when available and can fall back to select-all and paste in the virtual desktop. `type_text` sends individual X11 key events for characters on the keymap, up to 4,096 bytes. Check focus first. Avoid putting private input on the command line.

### Capture a region

Inspect the target with a single frame before a coordinate click. Choose a new filename in a private directory. The CLI creates a JPEG with owner-only permissions and refuses to overwrite an existing file.

```sh
vassago capture --output crop.jpg --frames 1 --x 100 --y 50 --width 400 --height 300
```

The CLI defaults to one frame. MCP defaults to six. JSON metadata includes `grid`, `tile`, `region` and `times_ms`. Inspect the JPEG, then pass the returned JSON field `expect_frame` to `vassago act --action click --x 220 --y 180 --expect-frame GUARD`. Use original framebuffer coordinates, including the crop offset. A still image can be scaled down to fit 900 × 900. A small, tight crop avoids downsampling and unrelated changes outside the area.

For motion, use `vassago capture --output motion.jpg --frames 6 --interval-ms 220` or the viewer's **Capture contact sheet**. The server accepts 1–9 frames spaced 100–500 ms apart. The daemon accepts one capture at a time. CLI and MCP captures appear in **Activity**. The browser builds its own contact sheet locally from the viewer canvas, so it adds no capture event. Multi-frame sheets have no frame guard. Try [Board Lab](../benchmarks/chess/) or [Relay Run](../benchmarks/arcade/) with synthetic data.

## Progress and notifications

```sh
vassago agent-status --phase working --label 'Checking the export'
vassago notify --kind waiting --title 'Review needed' --body 'Inspect the preview'
vassago agent-status --phase done --label 'Export verified'
```

Progress phases are `idle`, `working`, `waiting`, `done` and `error`. Keep labels public, single-line and at most 120 characters. The last three phases can trigger cues. `notify` accepts `info`, `attention`, `paused`, `waiting`, `done` or `error`. Keep titles within 120 characters and bodies within 240.

- Start with `--no-sound` or `--no-notify` to disable the corresponding host cue. The environment alternatives are `VASSAGO_SOUND=off` and `VASSAGO_NOTIFY=off`. Each setting falls back to its `OPTICDECK_` counterpart when unset. The viewer also has a **Sound cues** toggle.
- The daemon checks whether the host reports inhibited notifications. It suppresses popups and normally sound while inhibited. Fullscreen detection depends on the desktop. `--sound-in-fullscreen` allows host audio in that state. Explicit `notify --sound` can force an audio cue.
- Delivery depends on the host notification service and sound player. Inspect `popup_sent` and `suppressed` for a notification request. A recorded request alone cannot confirm a person saw it.

## Optional host integrations

### KDE and KWin

`vassago kwin status` inspects the host. `vassago kwin install-rules --desktop auto` adds a viewer rule for focus prevention and optional desktop placement. Choose a name, number or UUID for a specific desktop. `vassago kwin uninstall-rules` removes the rule. Setup can request it with `--kwin-rules`. `vassago open --background` tries an iconified launch with `kstart` where available. Browser and window manager behavior can vary.

### Share the real desktop

**Host view shares real screen contents.** Run it only when you intend to share that display. It uses a separate foreground process, viewer and credentials. End the share with `Ctrl+C`. The virtual session's MCP tools, app launcher and clipboard API are separate.

| Mode | Command | Requirement |
| --- | --- | --- |
| Wayland monitor, read-only | `vassago host-view` | TigerVNC `w0vncserver` and portal approval |
| Wayland with input | `vassago host-view --allow-input` | Approve sharing with input |
| Native X11 display | `vassago host-view --x11` | TigerVNC `x0vncserver` and approval per connection. Add `--allow-input` to permit input. |

On KDE Wayland, `--monitor-scale 0` uses automatic detection. If the pointer misses its target, supply the monitor scale from 1 to 8, such as `--monitor-scale 3` for 300%.

### RustDesk inside a virtual session

Install [RustDesk](https://rustdesk.com/docs/en/client/) on `PATH` or put its executable AppImage at `${XDG_DATA_HOME:-$HOME/.local/share}/vassago/RustDesk.AppImage`. The previous `opticdeck` subdirectory also works. Run `vassago rustdesk` and `vassago open` to use its outgoing client in a virtual desktop. Select the destination manually and follow RustDesk's approval flow. See the [limits of the recorded test](VALIDATION.md#opticdeck-030).

## Troubleshooting

| Symptom | Check |
| --- | --- |
| The viewer looks empty | Check the state directory, run `vassago windows` and inspect `vassago status` for a semantic error. |
| Native controls are missing | Try the correct toolkit preset, wait for the window and compare `tree --fresh` to the live screen. Use capture for opaque UI. |
| A click was rejected | Inspect **Failures**, then check the pause state, target and latest revision. Reacquire the target before retrying. |
| A session fails to start | Check `daemon.log` privately in the selected directory. Verify Xvnc or Xtigervnc, Openbox, D-Bus and AT-SPI2 are installed and the directory is private. |
| The client lists only five tools | Check the configured binary, upgrade from the historical release and restart the MCP client. |
