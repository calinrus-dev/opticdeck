# Vassago

Vassago gives an agent a Linux desktop of its own. Run a native app in the background, find its controls by role and name, and check what changed after each action. Open the viewer to watch the same desktop, inspect the activity history, pause the agent or take the keyboard and mouse.

[First session](#first-session) · [Watch an agent](docs/USAGE.md#watch-an-agent) · [MCP tools](docs/USAGE.md#mcp-tools) · [Architecture](docs/adr/0001-architecture.md) · [Benchmarks](docs/BENCHMARKS.md) · [Validation](docs/VALIDATION.md)

![Vassago showing Board Lab after e4 and Nc6. The Activity panel lists the launch, clicks and capture with their times and locations.](docs/images/activity.png)

[![CI](https://github.com/calinrus-dev/vassago/actions/workflows/ci.yml/badge.svg)](https://github.com/calinrus-dev/vassago/actions/workflows/ci.yml) [![Latest release](https://img.shields.io/github/v/release/calinrus-dev/vassago)](https://github.com/calinrus-dev/vassago/releases/latest) [![License MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Which build do I need?

| Build | What you can do |
| --- | --- |
| **Vassago from `main`** (`0.5.0-dev`) | Start a desktop, launch apps, wait for controls, manage windows and review the session through [12 MCP tools](docs/USAGE.md#mcp-tools). Use the CLI or viewer independently. |
| [OpticDeck v0.3.0](https://github.com/calinrus-dev/vassago/releases/tag/v0.3.0) | The Linux amd64 archive contains the previous CLI. Start the session separately. Its [five MCP tools](https://github.com/calinrus-dev/vassago/blob/v0.3.0/cmd/semadesk/mcp.go) are `status`, `observe`, `act`, `update_progress` and `capture`. |
| [Windows companion](docs/WINDOWS.md) | Inspect or invoke native controls in one visible Windows process. This experimental PowerShell tool runs independently of the Linux desktop. |

Vassago was previously called OpticDeck and SemaDesk. The Linux build keeps `opticdeck` and `semadesk` as aliases. See [upgrading an existing setup](docs/USAGE.md#upgrade-an-existing-setup) if an agent still lists five tools.

## First session

On Linux, install Git, Make and [Go 1.25 or later](go.mod). Review the [runtime installer](scripts/install-deps.sh) before running it. It installs system packages for TigerVNC, Openbox, D-Bus, AT-SPI2, fonts and desktop utilities. TigerVNC needs Unix socket support. The exercise below also needs `gtk-builder-tool` and `jq` (`libgtk-3-bin` and `jq` on Debian or Ubuntu).

```sh
git clone https://github.com/calinrus-dev/vassago.git
cd vassago
./scripts/install-deps.sh
make build
./bin/vassago version
```

From the repository root, toggle the checkbox in the [GTK fixture](tests/fixture.ui). This uses a private session and closes it on exit, even if a check fails. The browser stays closed.

```sh
(
  set -eu
  state=$(mktemp -d)
  ./bin/vassago start --state-dir "$state" --no-sound --no-notify >/dev/null
  trap './bin/vassago stop --state-dir "$state" >/dev/null' EXIT
  ./bin/vassago launch --state-dir "$state" -- gtk-builder-tool preview "$PWD/tests/fixture.ui"
  ./bin/vassago wait --state-dir "$state" --match 'Comprobación' | jq -e .satisfied
  checkbox=$(./bin/vassago tree --state-dir "$state" --compact --fresh --match 'Comprobación' |
    jq -er '.controls[] | select(.role == "checkbox") | .id')
  ./bin/vassago act --state-dir "$state" --action click --node "$checkbox" --expect-name 'Comprobación'
  ./bin/vassago tree --state-dir "$state" --compact --fresh --match 'Comprobación'
  ./bin/vassago report --state-dir "$state" --markdown
)
```

Look for `checked` in the control's `states` and a successful `click` in the report. The report tells you that the input succeeded. Reading the checkbox back verifies its effect in GTK. The private state directory can retain a daemon log and lock file after shutdown.

**Keep session URLs private.** They can grant access to the desktop and let a client launch processes with your Linux permissions. Vassago uses a separate display, session bus, clipboard and temporary app profiles. Apps retain your file and network access. Read the [trust model](SECURITY.md) before connecting an agent.

## Connect an agent

`make install` installs the binary in `~/.local/bin` by default, plus the aliases, agent skill, icon and desktop launcher. Put that directory on your `PATH`. Preview the changes for a single client before writing its configuration.

```sh
make install
vassago setup --list
vassago setup --client codex --dry-run
vassago setup --client codex --skill-file "$PWD/SKILL.md"
```

Reload the client and ask it to open the GTK fixture, check **Comprobación** and verify the result. Run `vassago open` to watch its default session. See [client setup](docs/USAGE.md#connect-a-client) for Antigravity, Claude Code, Cursor, OpenCode and manual registration.

## What the agent can see

| Surface | Observation | Input |
| --- | --- | --- |
| GTK, Qt Widgets, Electron | Accessible controls, names, states and actions via AT-SPI2 | Target a node and guard against a changed name or revision. |
| Games, canvases, custom widgets | A `vision_fallback` region for windows without actionable controls, or a [cropped JPEG](docs/USAGE.md#capture-a-region) from the CLI or MCP | Use native framebuffer coordinates and check a single-frame guard before clicking. |
| Virtual windows | X11 IDs, titles, bounds and stacking order | Focus, move, resize, maximize, minimize, restore or close. |
| Session activity | Live events and a bounded history, with JSON and Markdown reports | Pause input, take control, return control or stop the session. |

A Go daemon embeds the viewer and noVNC. The browser draws semantic HTML controls over a live framebuffer. The CLI and MCP server can operate with no viewer connected. [Follow an action through the code](docs/REPOSITORY.md).

## Measurements

On a Linux i7-12700H, these were the median times per operation over five runs of each Go benchmark. The [commands and allocation counts](docs/BENCHMARKS.md#go-benchmarks) give the full workload.

| Operation | [Before](https://github.com/calinrus-dev/vassago/commit/569cbc941cd895c0d6449ff4c14102538854760e) | Vassago |
| --- | ---: | ---: |
| Enumerate eight X11 popup windows in Xvfb | 1.072 ms | 0.395 ms |
| Find the visible region of one control | 971 ns | 71 ns |
| Parse one keyboard shortcut | 4,305 ns | 245 ns |
| Append an event to a full 500-entry history, no viewers | 2,617 ns | 227 ns |

Only the window scan includes X11 calls. To measure a running desktop, the [toolkit harness](docs/BENCHMARKS.md#vassago-development-build) read three controls in each app for 30 rounds, then verified text entry, checkbox state and a button result. The development build produced these medians.

| Toolkit | Full tree | Compact tree | Full CLI time | Compact CLI time |
| --- | ---: | ---: | ---: | ---: |
| GTK 3 | 2,389 B | 398 B | 7.00 ms | 6.59 ms |
| Qt 6 | 2,101 B | 398 B | 6.13 ms | 6.88 ms |
| Electron 43 | 5,391 B | 377 B | 7.88 ms | 7.75 ms |

The compact response was smaller in all three apps. The compact command had a lower median time in GTK and Electron and a higher one in Qt. These figures include CLI startup and local HTTP access to the latest tree. See the [method](docs/BENCHMARKS.md#method) for p95 times, screenshots and a separate historical Electron run.

## Development

```sh
make test race vet smoke
npm ci --ignore-scripts
make frontend-test
```

The race detector needs a C compiler. Smoke tests use `gtk-builder-tool` and `xmessage`. Browser tests need Chromium. See [live browser checks](docs/VALIDATION.md#live-browser-and-gtk) and the [CI workflow](.github/workflows/ci.yml).

[Contributing](CONTRIBUTING.md) · [Repository layout](docs/REPOSITORY.md) · [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md)
