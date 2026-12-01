# Toolchain and dependency policy

PiTV's daemon is built as a precompiled binary. Go and Node are development and
CI tools; installing or running either compiler/runtime on the Pi is not part of
the appliance contract. The signed release artifact flow is owned by #35 and is
not yet available; the current installer requires a prebuilt `pitv-daemon` file.

## Pinned development toolchains

- Go `1.27.4` (`.go-version`): test, lint, fuzz, and Linux ARM64 build.
- Node.js `22.23.4` (`.nvmrc`): existing local browser-verification clients use
  the built-in WebSocket API and need Node 22 or newer.
- CI scanners: `golangci-lint v2.15.0` and `go-licenses v2.0.1`.
- GitHub Actions are pinned to immutable commit SHAs in `.github/workflows/ci.yml`.
  Dependabot checks the pins and Go modules weekly.

The `go` directive in `go.mod` remains the source-language compatibility floor;
CI uses the pinned, patched Go toolchain above. Runtime modules must be direct,
versioned in `go.mod`, and checksum-verified by `go.sum`.

## Runtime module inventory

| Module | Version | Purpose | License | Provenance |
|---|---:|---|---|---|
| `github.com/gorilla/websocket` | `v1.5.3` | WebSocket transport | BSD-2-Clause | [upstream](https://github.com/gorilla/websocket), checksum in `go.sum` |

PiTV source is MIT licensed in [`LICENSE`](../LICENSE). CI runs `go mod verify`
and `go-licenses check ./...`; update this inventory and review license changes
whenever the module graph changes. CI tools (`golangci-lint` and `go-licenses`)
are installed at exact versions and do not enter the daemon's module graph.
