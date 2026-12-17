# Code map

## Follow one click

1. [CLI dispatch](../cmd/vassago/main.go) and [MCP tools](../cmd/vassago/mcp.go) submit the same [action structure](../internal/model/model.go) over local HTTP. The [browser overlay](../internal/web/assets/overlay.js) uses the semantic WebSocket.
2. [The server](../internal/server/server.go) serializes input against takeover, checks pause and refreshes the target. An observation guard can reject a request before dispatch. [Frame validation](../internal/server/capture.go) samples the original crop.
3. [The semantic engine](../internal/semantic/engine.go) matches the observed node to an AT-SPI2 object. [Geometry](../internal/semantic/geometry.go) accounts for covering windows. A native click can invoke the control's accessible action. Explicit coordinates use [X11 input](../internal/desktop/desktop.go).
4. [Session reporting](../internal/server/report.go) assigns the next event sequence number and publishes the outcome. [Activity](../internal/web/assets/activity.js) displays the result and can outline the original location without sending input.
5. The next semantic scan publishes a diff if the desktop changed. [Compact output](../cmd/vassago/compact.go) selects relevant controls for the CLI and MCP. A fresh observation checks the app's response.

Read [ADR 0001](adr/0001-architecture.md) for wire formats, recovery and trust boundaries. Run the [GTK example](../README.md#first-session) to follow the same path with a real control.

## Where to make changes

| Area | Source | First check |
| --- | --- | --- |
| Session startup, temporary profiles, guardian | [CLI](../cmd/vassago/main.go), [session](../internal/session/) | [Lifecycle tests](../internal/session/session_test.go) and [smoke tests](../tests/e2e_test.go) |
| Agent setup and launch presets | [setup](../cmd/vassago/setup.go), [launch](../cmd/vassago/launch.go), [skill](../SKILL.md) | [Client setup tests](../cmd/vassago/setup_test.go) |
| MCP tools and stdio transport | [Tool definitions](../cmd/vassago/mcp.go) | [Live MCP workflow](../tests/mcp_test.go) |
| Accessibility, clipping, toolkit roles | [semantic](../internal/semantic/) | [Geometry tests](../internal/semantic/engine_test.go) and [toolkit fixtures](../benchmarks/) |
| Window discovery, keyboard, clipboard, pixels | [desktop](../internal/desktop/) | [Disposable display test](../internal/desktop/integration_test.go) |
| Session protocol and reports | [model](../internal/model/), [server](../internal/server/) | [Session tests](../internal/server/server_test.go), [report tests](../internal/server/report_test.go) |
| Captures and frame guards | [CLI and MCP reader](../cmd/vassago/capture.go), [capture service](../internal/server/capture.go) | [Changed-frame test](../internal/server/agent_test.go) |
| Viewer, semantic overlay, noVNC | [web assets](../internal/web/assets/), [RFB proxy](../internal/server/rfb.go) | [DOM tests](../tests/frontend.cjs), [live browser](../tests/browser.cjs), [RFB tests](../internal/server/rfb_test.go) |
| Host monitor sharing | [host command](../cmd/vassago/host_linux.go), [separate viewer](../internal/host/) | [Host route tests](../internal/server/host_view_test.go) |
| Host notifications and KDE rules | [notify](../internal/notify/), [KWin](../internal/kwin/) | [Cue tests](../internal/notify/notify_test.go), [KWin tests](../internal/kwin/kwin_test.go) |
| Independent Windows companion | [PowerShell](../cmd/vassago-win/) | [Native WPF smoke test](WINDOWS.md#native-smoke-test) |

## Build and distribution

[Make](../Makefile) builds `bin/vassago` with two compatibility symlinks. The [packaging directory](../packaging/) supplies the desktop launcher and icon. [Scripts](../scripts/) install dependencies, launch a browser, run smoke tests and refresh vendored noVNC assets. See the [CI workflow](../.github/workflows/ci.yml) and [validation guide](VALIDATION.md).

Keep session state, app profiles, local dependencies and test captures out of release archives. Include [third-party notices](../THIRD_PARTY_NOTICES.md) and their licenses in source and binary distributions.
