# Performance measurements

## Go benchmarks

These measurements compare [`569cbc9`](https://github.com/calinrus-dev/vassago/commit/569cbc941cd895c0d6449ff4c14102538854760e) with the Vassago changes on 2026-12-17. Both builds used the same benchmark functions on Linux amd64, Intel Core i7-12700H, Go 1.27.5-X:nodwarf5. Each cell is the median of five runs with `-cpu=1`. Times and allocations are per operation.

| Benchmark | Before | Vassago | Allocations before → after | Bytes before → after |
| --- | ---: | ---: | ---: | ---: |
| [WindowScan](../internal/desktop/integration_test.go) | 1,072,425 ns | 394,587 ns | 673 → 545 | 40,264 → 32,389 |
| [ControlGeometry](../internal/semantic/projection_test.go) | 971.0 ns | 70.51 ns | 8 → 0 | 768 → 0 |
| [KeyBinding](../internal/semantic/projection_test.go) | 4,305 ns | 245.1 ns | 28 → 3 | 2,816 → 64 |
| [FullTimeline](../internal/server/history_bench_test.go) | 2,617 ns | 226.7 ns | 1 → 1 | — |

- **WindowScan** enumerates eight mapped, titled override-redirect windows on a disposable Xvfb display. It includes local X11 round trips and excludes D-Bus. The desktop now sends several independent X11 requests before waiting for replies and preserves the existing event mask on a window.
- **ControlGeometry** matches one control to its parent window and clips the visible rectangle against two other windows. **KeyBinding** parses a single accelerator. Both start after the accessibility data has arrived.
- **FullTimeline** inserts one timestamped action after the 500-entry buffer fills. The circular buffer overwrites one slot. Reading a report still copies entries into sequence order. This test has no connected viewers and excludes JSON encoding and network delivery.

Run from the checkout root with `xvfb-run` and `xauth` installed for the last command. Only point `SEMADESK_TEST_DISPLAY` at a disposable display.

```sh
go test ./internal/semantic -run '^$' -bench '^Benchmark(ControlGeometry|KeyBinding)$' -benchmem -cpu=1 -count=5 -benchtime=300ms
go test ./internal/server -run '^$' -bench '^BenchmarkFullTimeline$' -benchmem -cpu=1 -count=5 -benchtime=300ms
xvfb-run -a sh -c 'SEMADESK_TEST_DISPLAY="$DISPLAY" go test ./internal/desktop -run "^$" -bench "^BenchmarkWindowScan$" -benchmem -cpu=1 -count=5 -benchtime=500ms'
```

To run the same benchmark functions against the earlier code, unpack the baseline into a temporary directory. The old Go module used the name `semadesk`. Run the three commands above again from that directory. The `-run '^$'` option skips the regression tests added alongside the benchmarks.

```sh
baseline=$(mktemp -d)
git archive 569cbc9 | tar -x -C "$baseline"
for file in internal/semantic/projection_test.go internal/server/history_bench_test.go internal/desktop/integration_test.go
do
  sed 's|github.com/calinrus-dev/vassago/internal/|github.com/calinrus-dev/semadesk/internal/|g' "$file" > "$baseline/$file"
done
cd "$baseline"
```

These results cover individual operations under one workload. They do not measure app startup, the latency of a full accessibility scan, the response of the browser UI or overall agent throughput.

## Toolkit benchmark

The [harness](../benchmarks/run.cjs) runs three small desktop apps inside Vassago. The GTK 3 app
uses GTK widgets through PyGObject, the Qt 6 app uses Qt Widgets, and the
Electron app renders local HTML. They share the same workload. Vassago
discovers a text box, checkbox, and button by role and name, enters Unicode
text, enables the checkbox, and reads the result of pressing the button.
Each check reads the resulting app state through the semantic tree.

### Reproduce

Install the [Linux prerequisites](../README.md#first-session). The benchmark
also needs Node.js and npm for Playwright, a sandbox-capable Chromium or Chrome
installation for the viewer, Python 3 with PyGObject and GTK 3 typelibs,
and a C++ compiler with `pkg-config` and Qt 6 Widgets development headers.
Use a packaged Electron runtime with its sandbox available.

```sh
make build
npm ci --ignore-scripts
ELECTRON=/usr/bin/electron43 node benchmarks/run.cjs
```

If Electron is on `PATH` as `electron`, omit `ELECTRON`. Set
`CHROMIUM_EXECUTABLE` if the viewer is outside `/usr/bin/chromium`. Pass
`gtk`, `qt`, or `electron` as arguments to run a subset. The harness uses
the checkout's built CLI by default. Set `VASSAGO` to an absolute binary
path to measure another build.

```sh
ELECTRON=/usr/bin/electron43 VASSAGO_BENCH_RAW=1 \
  node benchmarks/run.cjs > benchmark.json
```

`VASSAGO_BENCH_SAMPLES` changes the recorded rounds per app from the default
of 30. The JSON records the binary version and SHA-256, environment versions,
metrics, and action checks. With `VASSAGO_BENCH_RAW=1`, it also records
the bytes and elapsed time from each measured sample.

### Method

The harness starts each app in its own temporary Vassago session with a
1280 × 800 framebuffer. The Qt and Electron fixtures use the corresponding
`launch --toolkit` presets. Electron's fixture uses an isolated, sandboxed
renderer. The Playwright viewer also uses its browser sandbox. The fixtures
perform no network requests and use synthetic input.

After the browser connects and all three controls appear, each round reads
the full CLI tree, reads the compact CLI tree, and captures the noVNC canvas as
a native-size PNG. The programs and windows are stable during sampling. The
harness rotates acquisition order and discards the first five warmup rounds.
It reports the median and nearest-rank p95. JSON sizes are the bytes written
to stdout. PNG sizes are the encoded screenshot bytes.

CLI latency includes process startup, local HTTP, and writing the tree.
The tree comes from the daemon's latest accessibility snapshot. PNG latency
includes Playwright's capture and encoding of the already connected viewer.
The timings omit application startup, AI model processing, and data transfer
to a remote service. The harness verifies the three app state changes after
sampling.

### Vassago development build

The GTK, Qt and Electron workloads ran on 2026-12-17 on CachyOS x86-64, Intel Core i7-12700H, TigerVNC 1.16.2, AT-SPI2 2.62.2, GTK 3.24.52, Qt 6.12.1, Electron 43.8.9, Chromium 159.0.8154.58, Node.js 24.24.0 and Playwright 1.65.1. The [development binary](https://github.com/calinrus-dev/vassago/commit/7b2ff38c2de8fc71f9e8446ff2976c12fae58462) reported `0.5.0-dev` with SHA-256 `49213094e85b879563a570156b686262488c64877e368537400b9ecda6f4b89a`.

```sh
node benchmarks/run.cjs gtk qt
ELECTRON=/usr/bin/electron43 node benchmarks/run.cjs electron
```

After five warmups each toolkit ran 30 rounds. GTK exposed seven nodes, Qt six and Electron nineteen. All three exposed three compact controls and no fallback regions. Each run verified the resulting text, checked state and button result.

| Toolkit | Acquisition | Median bytes | p95 bytes | Median ms | p95 ms |
| --- | --- | ---: | ---: | ---: | ---: |
| GTK 3 | Full tree JSON | 2,389 | 2,389 | 7.00 | 10.83 |
| GTK 3 | Compact tree JSON | 398 | 398 | 6.59 | 10.48 |
| GTK 3 | noVNC canvas PNG | 24,872 | 24,872 | 95.46 | 107.44 |
| Qt 6 | Full tree JSON | 2,101 | 2,101 | 6.13 | 9.12 |
| Qt 6 | Compact tree JSON | 398 | 398 | 6.88 | 8.67 |
| Qt 6 | noVNC canvas PNG | 19,363 | 19,363 | 94.25 | 103.62 |
| Electron 43 | Full tree JSON | 5,391 | 5,391 | 7.88 | 9.22 |
| Electron 43 | Compact tree JSON | 377 | 377 | 7.75 | 9.85 |
| Electron 43 | noVNC canvas PNG | 24,788 | 24,788 | 114.06 | 127.72 |

Here the full tree includes recent activity while the compact command requests a snapshot without history. Both use a separate CLI process per sample. The compact response is smaller in every fixture. The Qt compact command took longer at the median than the full tree. The timings depend on process startup and local load. The historical data below uses a different binary and software environment, so comparing the two tables cannot isolate a speed change.

### Recorded run

OpticDeck 0.3.0 on CachyOS x86-64, Intel Core i7-12700H, on 2026-11-15.
TigerVNC 1.16.2, AT-SPI2 2.62.1, GTK 3.24.52, Qt 6.12.0, Electron
43.8.9, Chromium 157.0.8103.78, Node.js 24.22.3, and Playwright 1.65.1.
The executable SHA-256 was
`ae3147556ff28e595352c6ceae6ef11df0caca505572024351f308391db3deb1`.

| Toolkit | Acquisition | Median bytes | p95 bytes | Median ms | p95 ms |
| --- | --- | ---: | ---: | ---: | ---: |
| GTK 3 | Full tree JSON | 1,971 | 1,971 | 9.04 | 12.21 |
| GTK 3 | Compact tree JSON | 398 | 398 | 8.64 | 10.34 |
| GTK 3 | noVNC canvas PNG | 26,666 | 26,666 | 102.87 | 120.77 |
| Qt 6 | Full tree JSON | 1,682 | 1,682 | 7.47 | 9.65 |
| Qt 6 | Compact tree JSON | 398 | 398 | 8.07 | 11.80 |
| Qt 6 | noVNC canvas PNG | 20,444 | 20,444 | 103.29 | 114.63 |
| Electron | Full tree JSON | 4,971 | 4,971 | 8.36 | 15.40 |
| Electron | Compact tree JSON | 377 | 377 | 8.12 | 13.72 |
| Electron | noVNC canvas PNG | 26,068 | 26,068 | 102.16 | 122.68 |

| Toolkit | Nodes in full tree | Controls in compact tree | PNG / compact bytes | PNG / compact median time |
| --- | ---: | ---: | ---: | ---: |
| GTK 3 | 7 | 3 | 67.0× | 11.9× |
| Qt 6 | 6 | 3 | 51.4× | 12.8× |
| Electron | 19 | 3 | 69.1× | 12.6× |

All three apps exposed the three expected controls and returned the expected
Unicode value, checkbox state, and button result. None used visual fallback
for this workload.

## What the results cover

The recorded runs each describe small comparable interfaces on one machine. A
small PNG may still require visual interpretation, while a JSON tree does
not describe the pixels. Payload bytes do not establish model input tokens or
cost. Real screens, viewport sizes, and accessibility trees can change the
result. FL Studio under Wine and Blender's custom UI are outside this run.
If they expose only window-level semantics, use the corresponding visual
fallback region for work inside that window.
