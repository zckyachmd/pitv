# Local and CI validation

Use the pinned development versions in [DEPENDENCIES.md](DEPENDENCIES.md).
GitHub Actions runs the same host checks on pull requests and pushes to `main`.
Any test, lint, dependency, or build command failure fails its job.

The lint step gates diagnostics introduced by the current PR. The existing
baseline contains 63 golangci-lint findings (49 unchecked-return and 14
staticcheck findings); those are not silently treated as newly passing work,
and a full-tree lint gate requires a separately reviewed cleanup.

Install the two pinned local analysis tools outside the runtime module graph:

```sh
GOBIN="$(go env GOPATH)/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOBIN="$(go env GOPATH)/bin" go install github.com/google/go-licenses/v2@v2.0.1
```

## Go and protocol checks

```sh
go test ./...
go test -race ./...
go test ./daemon -run '^$' -fuzz '^FuzzParseWSInput$' -fuzztime=15s -parallel=2
go vet ./...
golangci-lint run --timeout=5m --new-from-rev=origin/main
scripts/verify-dependencies.sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-buildid=' -o /tmp/pitv-daemon ./daemon
scripts/check-arm64-elf.sh /tmp/pitv-daemon
```

The fuzz run exercises the bounded WebSocket protocol decoder. The ordinary Go
suite also runs its seed corpus and malformed-input regression cases.

## Host browser integration checks

These checks need Node 22 or newer, Google Chrome, and free local ports 8090 and
9222. They use disposable loopback services and simulated phone commands; they
do not qualify TV hardware or third-party provider playback.

The scripts verify D-pad focus and text injection, browser crash/hang recovery,
pairing and authenticated controls, origin checks, replay rejection, revocation,
and malformed/unknown command rejection.

```sh
go build -o pitv-daemon ./daemon
CHROME=google-chrome scripts/verify.sh
CHROME=google-chrome scripts/verify-recovery.sh
CHROME=google-chrome scripts/verify-security.sh
```

The installer requires the prebuilt binary at the repository root before it
starts package or system changes. The signed artifact download and distribution
flow remains #35's work.

## Physical acceptance

CI does not run or satisfy physical Pi acceptance. Record Pi model, OS/kernel,
Chromium/runtime versions, display and audio setup, workloads, sample counts,
raw sanitized measurements, and pass/fail/blocked/not-run results using the
[benchmark protocol](PERFORMANCE/BENCHMARK_PROTOCOL.md). Only issue owners #3
and release gates #44, #47, #51, and #70 may accept their specified physical
criteria.
