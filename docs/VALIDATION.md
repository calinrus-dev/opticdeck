# Validation

Use the [first session](../README.md#first-session) for a single real app and the checks below for changes to the daemon, CLI, viewer or protocol. Run them from the repository root. The [CI workflow](../.github/workflows/ci.yml) separates Linux and Windows.

## Linux checks

Use Go 1.25 or later, Make and a C compiler for the race detector. The integration tests need Unix sockets and loopback TCP. Review [the dependency installer](../scripts/install-deps.sh) first. On Debian or Ubuntu add `libgtk-3-bin` and `x11-utils` for `gtk-builder-tool` and `xmessage`.

```sh
./scripts/install-deps.sh
make build test race vet smoke
```

| Check | What to look for |
| --- | --- |
| `make test` | [Session tests](../internal/server/server_test.go) cover revision gaps, input arbitration and disconnects. [Report tests](../internal/server/report_test.go) exercise the 500-event limit, sequence order, skipped history, rejected actions and omission of sensitive inputs. |
| `make race` and `make vet` | No race reports or diagnostics. Tests that require a disposable desktop have separate opt-in commands below. |
| `make smoke` | A real TigerVNC session exercises GTK controls, Unicode, protected fields, popup menus, opaque X11 fallback, shutdown and guardian cleanup after `SIGKILL`. |
| [MCP workflow](../tests/mcp_test.go) in `make smoke` | A local stdio client calls all 12 tools, checks the GTK result after a guarded click, reads a JPEG and verifies the final report. |
| [First session](../README.md#first-session) | Confirm that GTK reports `checked` after clicking **Comprobación**. Check the report for the matching successful click. |

### Installation and aliases

CI installs into a temporary prefix and checks that `vassago`, `opticdeck` and `semadesk` report the same version. It registers Codex in a disposable home and compares the installed skill with [SKILL.md](../SKILL.md). The [setup tests](../cmd/vassago/setup_test.go) cover preserving existing client options and handling invalid configurations.

### Process and X11 tests

CI runs both packages with the race detector. To run just the two integration tests, use the commands below. These Go tests retain the original environment variable names. `TestSessionProcessLifetime` starts its own Xvnc session. The second test needs Xvfb and `xauth`. It changes window geometry, sends input and exercises clipboard transfer, so use a disposable display exclusively.

```sh
SEMADESK_SESSION_INTEGRATION=1 go test -count=1 -run '^TestSessionProcessLifetime$' ./internal/session
xvfb-run -a sh -c 'SEMADESK_TEST_DISPLAY="$DISPLAY" go test -count=1 -run "^TestVirtualDisplayIntegration$" ./internal/desktop'
```

## Live browser and GTK

Use Node.js 24 and npm as in CI. `npm ci` installs the locked Playwright dependency. The tests use `/usr/bin/chromium` by default. Export `CHROMIUM_EXECUTABLE` with the full path if your browser is elsewhere. Build again with `make build` whenever you change embedded assets.

```sh
npm ci --ignore-scripts
make frontend-test
make build
(
  set -eu
  unset VASSAGO_URL SEMADESK_URL
  state=$(mktemp -d)
  ./bin/vassago start --state-dir "$state" --no-sound --no-notify >/dev/null
  trap './bin/vassago stop --state-dir "$state" >/dev/null' EXIT
  ./bin/vassago launch --state-dir "$state" -- gtk-builder-tool preview "$PWD/tests/fixture.ui"
  VASSAGO_STATE="$state/state.json" node tests/browser.cjs
)
```

The [DOM tests](../tests/frontend.cjs) simulate semantic messages and exercise incremental updates, revision recovery, keyboard input, protected fields and pending edits. The [live browser test](../tests/browser.cjs) opens a fresh browser context with a real daemon. Look for `PASS real browser` after the following checks.

- The viewer connects to noVNC, removes the credential from the address bar and reconnects on reload.
- GTK reports the new Unicode value and checkbox state. Protected values stay out of the tree and typed input stays out of the activity list.
- A stale name rejects a click. A two-frame API capture produces a 2 × 1 JPEG and **Locate** outlines its requested crop.
- Pause blocks actions and survives reload. Manual takeover checks clipboard transfer. Disconnecting the owner keeps the agent paused until control is explicitly returned.

### Check the viewer manually

Use [Watch an agent](USAGE.md#watch-an-agent) with the synthetic GTK fixture. Toggle **Follow latest**, select **Failures**, return to **All events**, inspect a **Locate** outline and confirm that the checkbox stays unchanged while you review history. Test keyboard navigation and a narrow viewport. Open **Report** before stopping the session. Review any screenshot for private data and credentials.

For the other targets, see the [Windows WPF test](WINDOWS.md#native-smoke-test) and [GTK, Qt and Electron workloads](BENCHMARKS.md#toolkit-benchmark). A distribution in the installer has a package recipe. Verify runtime behavior on that distribution separately.

## Keyboard input and motion

Run `node benchmarks/arcade/run.cjs` after `make build` with Chromium available. The [Relay Run fixture](../benchmarks/arcade/) uses synthetic data. The harness launches the app in a temporary desktop and verifies two relays, a blocked move, a dash and the final board position. Set `VASSAGO_ARCADE_FRAMES` to an empty directory to save four viewer screenshots with Playwright.

On the [development build](BENCHMARKS.md#vassago-development-build), the run reached column 9, row 2 with both relays lit. The app timer showed 6.5 seconds. This is a functional check of key presses and holds. The timer includes the game's own delays.

## Historical runs

These results describe earlier builds. The [Vassago measurements](BENCHMARKS.md#vassago-development-build) and CI results for your commit cover the current code.

### OpticDeck 0.3.0

- The [historical toolkit benchmark](BENCHMARKS.md#recorded-run) measured GTK, Qt Widgets and Electron controls over 30 rounds per toolkit. It reports median
  tree bytes and observation time.
- [Board Lab](../benchmarks/chess/) verified a full 63-ply game against its
  built-in opponent using the virtual desktop. The stale-observation regression
  moved a white pawn to e4, confirmed that e4 retained its ID with a new name,
  and verified that the old name, a stale coordinate revision, and a stale
  screenshot crop all rejected input. The next fresh scan reported the pawn.
- The MCP stdio server returned six live frames as a 65,609-byte JPEG over
  1.15 seconds during the e4 move. The Codex built-in viewer also rendered its
  own numbered six-frame preview. In a separate test with identical 480 ×
  300 tiles and JPEG quality, the numbered grid used 110,345 bytes versus
  97,760 bytes across six separate JPEGs. These are capture and transport
  measurements. Model token usage was outside the test.
- [Relay Run](../benchmarks/arcade/) exercised held keys, four directions,
  collision, and dash. One validated run finished with both relays in 3.5
  seconds.
- Native X11 host sharing was tested in Xvfb with Chromium, including consent,
  input in the shared desktop, and cleanup. KDE Wayland global shortcuts need
  bindings approved in the desktop portal. RustDesk opened as a visible
  virtual window with visual fallback. A remote connection remains untested.

### OpticDeck 0.2.0

On CachyOS with KDE Wayland and TigerVNC 1.16.2, the Codex built-in browser
displayed a shared 3840 × 2160 monitor after desktop approval. Keyboard and
pointer input reached native applications. The monitor was scaled to 300%.
Live testing compensated for that scale while debugging. The shipped
`--monitor-scale` option applies the same conversion in the RFB proxy. Go tests
cover both pointer formats and ensure an observer cannot send input.

The live Chromium test also passed for the Linux virtual session. Its GTK
fixture yielded 2,463 bytes for the full tree and 505 bytes in compact mode.
The size difference depends on the app. This test measured JSON bytes.

The Windows GitHub Actions runner passed the WPF companion smoke test. It
verified scoped inspection, the scan cap, password redaction, and invocation
of a real UI Automation button.

### SemaDesk 0.1.0

Validated locally on CachyOS (x86-64) with Go 1.27.4, TigerVNC 1.16.2,
AT-SPI2 2.62.1, GTK 3.24, Openbox 3.6, and Chromium 157. The live Chromium
test used an actual virtual session and checked noVNC, native ARIA controls,
Unicode edits, checkboxes, protected values, takeover, and clipboard access.
It also verified that the viewer removes the session token from the address
bar and reconnects after a reload. The [original viewer capture](images/desktop.png) dates from this run.
The RFB socket accepted a handshake with mode `0600` and
Xvnc had no TCP listeners.

`make test`, `make race`, `make vet`, `make frontend-test`, and `make smoke`
passed. The smoke run also checked a GTK menu extending beyond its parent,
visual fallback for X11 windows without semantic controls, and recovery
after `SIGKILL`.

### Original Debian run

The original integration run on 2026-11-13 used Debian 13 amd64, Go 1.24.13,
TigerVNC 1.15.0, GTK 3, Openbox, and Chromium with Playwright 1.57.0. It ran
on disposable virtual displays. This run preceded the change to a private
Unix RFB socket.

| Check | Coverage in that run |
| --- | --- |
| `make build` | Statically linked Linux amd64 executable |
| `make test`, `make race`, `make vet` | Unit tests, race detector, and Go static analysis |
| `make smoke` | Real Xvnc, D-Bus, Openbox, and GTK session |
| `node tests/frontend.cjs` | DOM behavior in Chromium |
| `node tests/browser.cjs` | Chromium against a live noVNC and GTK session |
| `TestSessionProcessLifetime` | Session processes stop when Openbox exits |
| `TestVirtualDisplayIntegration` | Window stacking, popups, decorations, XTest, and Unicode clipboard transfer above 64 KiB |
| GTK popup extending beyond its parent | All 14 items exposed, including the last item. Menu removed from the tree after closing |

The smoke test exercises the GTK tree, AT-SPI2 actions, UTF-8 text, password
redaction, window geometry, and visual fallback for an opaque X11 window.
It checks shutdown and recovery after `SIGKILL`, including cleanup of the
session's processes and temporary profiles.

The live browser test covers noVNC, accessible selectors, Unicode input, native
checkbox actions, takeover, the HTTP action guard, and bidirectional clipboard
access. The DOM test covers incremental updates, revision recovery, double
clicks, multiline text, Page Up and Page Down, and changes to protected fields.
It also checks that debounce, change, and blur events avoid duplicate writes
while preserving retries, A → B → A edits, and edits pending at takeover.
