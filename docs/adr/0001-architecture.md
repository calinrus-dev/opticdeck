# ADR 0001 · A virtual desktop with native accessibility controls

Accepted for Linux with TigerVNC and virtual X11.

## Decision

Run the app on its own X11 display. Let agents address native controls through AT-SPI2 and let a person watch the same display in a browser. Keep image capture available for custom drawing and direct human input available for takeover. The CLI and MCP clients can complete a session without a browser.

A single daemon owns the display connection, semantic tree and input arbitration. This gives the CLI, MCP server and viewer a common revision and pause state. A daemon restart also ends the lifetime of those IDs, activity counters and in-memory history.

## Runtime

Vassago uses Go and builds with `CGO_ENABLED=0`. The executable embeds the
HTTP server, WebSocket proxy, and browser assets. It uses
`github.com/godbus/dbus/v5` for D-Bus, `github.com/jezek/xgb` for X11 and XTest,
and `github.com/gorilla/websocket` for WebSockets. The versions are pinned in
`go.mod` and `go.sum`. Rust with `zbus`, `x11rb`, `axum`, `tokio`, and
`rust-embed` was also considered. Go kept the implementation of IPC, process
management, and HTTP in one small dependency set.

TigerVNC, Openbox, and AT-SPI2 are system packages. Vassago uses an
independent `DISPLAY` and D-Bus session address, sets GTK and Qt to use X11,
and strips the inherited Wayland display and host accessibility bus settings.
Temporary home and XDG directories prevent accidental reuse of host app
profiles or singleton sockets. Apps can open absolute host paths according
to the Linux user's permissions.

noVNC ships as local assets with its notices. The update script pins the
archive by SHA-256. Node and Playwright are development tools for browser
tests.

## Protocol

The CLI and MCP server use the daemon's authenticated loopback HTTP service. The browser uses HTTP plus two WebSockets. The [router](../../internal/server/server.go) and [JSON structures](../../internal/model/model.go) are the implementation reference. A session URL opens the viewer and sets an HTTP-only cookie. Local clients can send a Bearer credential.

| Endpoint | Contract |
| --- | --- |
| `GET /api/status` | Running state, dimensions, revision, node count, control, phase, summary, preferences and semantic errors |
| `GET /api/tree` | Snapshot. Use `fresh=1` to scan or `history=0` to omit the recent timeline. Compact CLI and MCP observations skip history. |
| `GET /api/windows`, `POST /api/window` | List virtual windows or submit a window operation. |
| `POST /api/wait` | Check all requested conditions until satisfied or timed out. Inspect `satisfied` in the response. |
| `POST /api/launch`, `POST /api/act` | Launch an argument vector or dispatch one input action. |
| `POST /api/capture` | JPEG with region, grid, tile and sample times in the compatible `X-OpticDeck-*` headers. A single frame also carries a frame guard. |
| `POST /api/control`, `POST /api/agent-status` | Change pause state or publish a progress update. |
| `GET /api/report` | JSON by default. Choose `format=markdown` or `limit=1` through `500`. |
| `GET` or `POST /api/preferences`, `POST /api/notify` | Read or change cue preferences, or request a notification. |
| `GET` or `POST /api/clipboard` | Manual lease owner reads or writes virtual clipboard text. |
| `POST /api/stop` | Request shutdown. |
| `/ws`, `/rfb` | Semantic events and commands on the first socket. The second proxies the noVNC framebuffer connection. |

### Semantic snapshots

A `snapshot` carries `revision`, `width`, `height`, `nodes`, `control`, summary metrics, preferences and optional agent status and history. Each accessible node has an ID derived from its D-Bus destination and object path. IDs can survive label changes. Validate intent before reusing one.

Apply a `diff` only when its `base` equals the local revision. Update the dimensions and listed `upsert` nodes, remove each ID in `remove`, then advance to `revision`. Preserve the DOM identity of unchanged controls. On a gap, send `{"type":"snapshot"}` over `/ws` and replace the local tree. Reconnect after a dropped slow client. The daemon coalesces events and periodically rescans to recover missing accessibility notifications.

A browser `action` message carries a request ID for its `result`. The ID is independent of the node ID. HTTP and WebSocket input share a serialized path. The daemon scans again for a node, coordinate or revision check and rejects changed name, revision or sampled-frame guards with `stale_observation`. A timeout on a native call leaves the outcome uncertain. Check the app before sending another action.

### Activity and recovery

The [in-memory history](../../internal/server/report.go) holds 500 entries. Appending after it fills replaces the oldest slot. The daemon copies the requested suffix into sequence order for reports and snapshots. Each connected client also receives a flat `type: "log"` message containing one entry and the current summary.

| Field | Meaning |
| --- | --- |
| `seq`, `time`, `source` | Session-local sequence starting at 1, UTC recording time and a display hint. The viewer uses WebSocket messages or an HTTP `X-Vassago-Source: viewer` header. HTTP defaults to `api`. Source labels grant no permissions. |
| `kind`, `action`, `ok` | The category is `action`, `launch`, `window`, `capture`, `phase`, `notify` or `control`. A control event records `pause`, `resume`, `takeover`, `release` or `disconnect`. |
| `node`, `target_role`, `target_name`, `window` | Optional resolved target. Labels are limited to selected roles and omitted for protected or editable controls. |
| `bounds`, `x`, `y` | Optional recorded target rectangle or native input point, in framebuffer pixels. Captures record the requested region. |
| `duration_ms`, `detail`, `code`, `error` | Optional timing, operation description and failure information. Recognized actions can report `paused`, `invalid_action`, `invalid_target`, `stale_observation`, `native_error` or `canceled`. |

A tree revision can stay unchanged through many activity events. Track event `seq` separately. On reconnect, merge the latest 100 entries from `snapshot.history` in order, ignoring duplicates already seen in this session. A sequence gap can be recovered from `GET /api/report?limit=500` while the missing entries remain in memory. Keep the gap visible if the history has already wrapped. Reset both counters for a new session. The [viewer](../../internal/web/assets/activity.js) keeps up to 200 rows and outlines historical geometry on request.

### Human control

Pausing blocks new input, launches and window operations and requests cancellation of an in-progress action. Takeover grants one viewer a private manual lease and closes earlier RFB connections. The RFB proxy enforces observer mode independently of the browser's `viewOnly` setting. An explicit release resumes the agent. Losing the owner connection clears the lease and leaves the agent paused until a human intervenes.

## Coordinates and stacking

AT-SPI `Component.GetExtents` provides screen coordinates. X11's
`TranslateCoordinates` and `_NET_FRAME_EXTENTS` identify client and frame
rectangles. `_NET_CLIENT_LIST_STACKING` orders windows from bottom to top.
The extractor correlates windows by process and geometry, clips rectangles
to the framebuffer, and excludes or clips covered hitboxes.

The framebuffer uses native pixels. The browser applies the same CSS
transform to the overlay and canvas, recalculating scale with
`ResizeObserver`. A window with no actionable semantics gets a
`vision_fallback` node. The node describes the region available for
inspection.

## Lifecycle and clipboard

`start` launches a supervisor in its own process group. A private lock
serializes each instance. The supervisor stops its children when it receives
a signal or when Xvnc, D-Bus, or Openbox exits. An external guardian watches
the supervisor's lifetime pipe and terminates its group after an unexpected
exit, including `SIGKILL`. The guardian checks the session path and ownership
before removing temporary profiles and authority files. The extractor bounds its AT-SPI2 traversal to 2,500 visited objects and a depth of 48, with timeouts on individual calls and scans.

The X11 clipboard uses `UTF8_STRING` and `TARGETS` with a 1 MiB limit. Oversized clipboard
transfers and incremental X11 `INCR` transfers are rejected. RFB clipboard
messages are disabled. The takeover owner can read and write UTF-8 clipboard
content over the web connection. Paste fallback uses Ctrl+V inside the
virtual display. The daemon and CLI work without an open browser tab.

## Trust boundaries

HTTP and WebSocket traffic stays on IPv4 loopback. The server checks
Host and Origin and requires a random token by default. TigerVNC exposes
RFB on a mode `0600` Unix socket in the private session directory and
disables RFB over TCP. X11 uses a separate cookie and disables TCP.
The [security policy](../../SECURITY.md) explains which protections this
provides and which permissions session apps retain.
