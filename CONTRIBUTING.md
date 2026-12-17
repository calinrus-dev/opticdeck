# Contributing to Vassago

Start with the [first session](README.md#first-session) and [code map](docs/REPOSITORY.md). For protocol, input and lifecycle work, read the [architecture decision](docs/adr/0001-architecture.md) and [security policy](SECURITY.md).

## Local checks

Use Linux with Go 1.25 or later and Make. Review [the runtime installer](scripts/install-deps.sh). The race detector needs a C compiler, and the smoke tests use `gtk-builder-tool` and `xmessage`. Browser tests use Node.js, npm and Chromium.

```sh
gofmt -w path/to/changed.go
make build test race vet smoke
npm ci --ignore-scripts
make frontend-test
```

Use a private `--state-dir` for every development session. Run [live browser checks](docs/VALIDATION.md#live-browser-and-gtk) after viewer or protocol changes. Run the [Windows smoke test](docs/WINDOWS.md#native-smoke-test) on an interactive Windows desktop when changing the companion. The [CI workflow](.github/workflows/ci.yml) lists the tools used for each job.

## Match tests to the change

- Reproduce the original behavior with a regression test. Integration tests need a disposable display, a private session bus, bounded timeouts and cleanup of the sessions they create.
- For UI changes, check keyboard input, focus, scaling and reconnects. Preserve DOM identity across semantic diffs. Verify that reviewing an old event never sends input.
- For protocol changes, document fields, recovery after missed revisions and event gaps, and what reaches the live viewer or an exported report. Keep CLI, MCP, viewer and [usage guide](docs/USAGE.md) in sync.
- For performance changes, compare the same workload on both builds. Include the command, hardware, sample count and [scope of the measurement](docs/BENCHMARKS.md).
- Update noVNC through [the vendor script](scripts/vendor-web.sh) with a pinned version and SHA-256 checksum. Retain the notices and licenses for distributed assets.

## Pull requests

Explain the observed problem, the new behavior, the checks you ran and any checks you could not run. For a UI change include a screenshot of a synthetic demo session. Check it for tokens, personal data and private app content.

Keep state directories, authentication tokens, X11 cookies, browser profiles and entered text out of the repository. Use the private reporting route in [SECURITY.md](SECURITY.md) for vulnerabilities.
