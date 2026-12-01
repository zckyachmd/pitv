# Requirement traceability and evidence ledger

Actual issue status on GitHub is authoritative. For each completed implementation, link PR, tests and sanitized evidence. #44 reviews every required v0.1 row. A later feature may not start before its admission gate.

| PRD | Implementation issues | Validation owner / evidence |
|---|---|---|
| R01 Input/control | #9 #12 #17 #18 #19 #60 | #3 #44: latency, queue, replay, reset |
| R02 Web remote | #20 #60 #69 | #69 #44: actual Safari/Chrome, gestures/reconnect |
| R03 Launcher/design | #21 #22 #53 #75 #76 #69 | #44: TV focus/offline and accessibility |
| R04 TLS/auth | #4 #5 #13 #14 #15 #58 #59 #60 #65 | #4 host evidence below. #69 #44: trust, pairing, role, revoke, origin |
| R05 Hybrid runtime/resource | [#53 candidate research](PERFORMANCE/RUNTIME_CANDIDATE_RESEARCH.md), #75 #76 #23 #24 #63 #77 | #3 #44: decoder, memory/CPU, storage, soak |
| R06 Providers | #8 #43 #75 #77 | #44: actual capability matrix |
| R07 Audio/display | #25 #26 #67 | #44: audible sound, hotplug and mode recovery |
| R08 Config | #6 #27 #28 #57 | #62 #44: write/concurrency, state, rollback |
| R09 Settings coverage | #28 #29 #30 #31 #32 #64 #66 #67 #68 | #69 #44: supported settings and role/confirmation |
| R10 DNS/privacy | #29 #30 #31 #32 #66 | #44: strict/no downgrade, external filtering, rollback |
| R11 CLI | #33 #38 #39 #41 #42 | #44: daemon-offline, JSON, dry-run |
| R12 Lifecycle | #34 #35 #36 #37 #42 #56 #61 #62 #63 | #44: install/migration/signature/update/purge |
| R13 Health/repair | #7 #38 #39 #40 #41 #57 #63 | #44: failure injection, bounds, no false readiness |
| R14 Keyboard-free/recovery | #22 #42 #59 #65 | #69 #44: offline Home, fresh onboarding and recovery |
| R15 Quality | #3 #10 #11 #44 #56 #62 | #44: CI, physical gate and upstream MIT |
| v0.2 native | #45 #46 #47 | #47: actual iOS/Android Wi-Fi parity |
| v0.3 BLE | #48 #49 #50 #51 | #51: BLE physical, failover/coexistence |
| v1.0 | #70 | #70: final operational/support qualification |

## Evidence record template
Requirement/issue ID; commit/PR; test type (static/unit/integration/simulation/physical); environment and versions; procedure/commands; expected/actual; artifact or sanitized trace link; result PASS/FAIL/BLOCKED/NOT RUN; limitation; reviewer. No placeholder PASS. Physical tests cannot be replaced by mocks. Before closure, reconcile traceability and update docs with actual implemented behavior.

## Recorded implementation evidence

- R04 / [#4](https://github.com/zckyachmd/pitv/issues/4) — Go decoder unit tests, race run, vet and Linux ARM64 cross-build passed on macOS ARM64. A loopback-only headless Chromium run passed 11 checks, including text, password, email with autocomplete enabled, and contenteditable fixtures. WebSocket state contained only `type` and `focus`, and synthetic input reached the focused fields. The synthetic fixture sentinel was absent from daemon logs. CDP malformed and exception responses yielded `unavailable`. OS-managed autofill, physical Pi and mobile qualification were not exercised by these fixtures. [PR #71](https://github.com/zckyachmd/pitv/pull/71)

## Integrated implementation checkpoint (v3)
- #4 PR #71 / 81f7ca3c: privacy capability-only response, host regression reported PASS; Pi/mobile and OS autofill pending. Ensure API docs match.
- #5 PR #74 / 1625bd21: auth persistence, revocation and fault tests reported PASS; physical interruption and marker failure recovery pending.
- #6 PR #73 / 0c1ff835: Jellyfin config persistence and fixtures reported PASS; physical interruption pending; full OS config engine remains #27.
- #7 PR #72 / a08b2da2: browser recovery host tests reported PASS; Pi timing pending; reuse supervisor recovery in #76.
All four merged into main and remain open pending final acceptance. [Execution checkpoint](EXECUTION_STATE.md). #44 now covers 60 v0.1 issues; it requires Home without Chromium, native/web transition, route isolation, profile recovery and native-media feasibility/fallback.

## Independent verification — 2026-12-01

- #3 physical inventory — Raspberry Pi 4 Model B Rev 1.1, Debian 13.8 ARM64, kernel `6.18.60+rpt-rpi-v8`. The read-only collector ran for 10.02 seconds; `MemAvailable` was 907,780→911,812 KiB, with no swap-in/out or OOM, temperature 43,329 m°C, and throttling `0x0`. `pitv.service` was not found and no Chromium package/process or media endpoint was observed. No workload, playback, display/audio, latency, or repeated-run acceptance was performed. [Sanitized record](PERFORMANCE/UPSTREAM_BASELINE.md). Physical evidence is inventory-only; #3 remains open.
- #3 shared-host PiTV idle samples — on 2026-12-01, three read-only 10.03–10.04-second runs of `scripts/benchmark-inventory.sh` were collected on z-server with the manual daemon active. Daemon PSS ranged 12,088–12,248 KiB and observed process CPU 0.20–0.40% of one core; `MemAvailable` increased in each run. Both HDMI ports were disconnected, so no kiosk, audio or media workload ran. This is post-install shared-host evidence, not an untouched baseline or performance qualification; exact run data and limits are in [UPSTREAM_BASELINE.md](PERFORMANCE/UPSTREAM_BASELINE.md). #3 stays open.
- #4–#7 integrated host checks — `go test ./...` and `go test -race ./...` each passed 82 tests; `go vet ./...` and Linux ARM64 cross-build passed. `scripts/verify.sh` passed 11/11 input/text checks; `scripts/verify-recovery.sh` passed 4/4 crash/hang/Home checks. These are host/simulated fixtures. No Pi timing, real power interruption, mobile, OS autofill, or physical display qualification is claimed; #4–#7 remain open.
- #9 — [PR #78](https://github.com/zckyachmd/pitv/pull/78) merged as `c8e7231` and issue closed after acceptance. Tests covered malformed/trailing/unknown JSON, invalid UTF-8, NaN/Inf/overflow/out-of-range deltas, oversized text, no runtime, CDP error/unknown outcome, and WebSocket result serialization. `scripts/verify-security.sh` passed 14/14 checks. No physical claim applies to this host-only input validation work.
- #8 — [PR #80](https://github.com/zckyachmd/pitv/pull/80), merged as `8978526`; issue closed after acceptance. Both `/api/launch` and remote `LAUNCH` resolve the same server-side catalog and apply identical URL, UA, codec, and input policy. A CDP fixture compared both paths for every registered ID; unknown/URL-shaped IDs, provider navigation failure, provider switching, and Home reset are covered. `go test ./...` and race each passed 102 tests, `go vet ./...` and Linux ARM64 cross-build passed, `scripts/verify.sh` passed 11/11, and `scripts/verify-security.sh` passed 14/14. Host-only dispatch evidence; provider playback, DRM behavior, and Pi runtime are not claimed.
- #10 — [PR #81](https://github.com/zckyachmd/pitv/pull/81), merged as `960b98a`; issue closed after both GitHub Actions jobs passed. The Go job passed unit/race, fuzz, vet/lint, module/license verification, ARM64 build and installer binary checks. The browser job passed input, recovery and security suites. Local fault probes confirmed broken tests, lint diagnostics and build errors fail their respective commands. All are host/CI evidence; no physical acceptance is claimed.
- #56 — [PR #82](https://github.com/zckyachmd/pitv/pull/82), merged as `5784ec7`; platform matrix and installer preflight published. `scripts/verify-platform.sh` accepts ARM64 Debian 13 Trixie and rejects ARMHF, Debian 12 and Ubuntu fixtures. `z-server` inventory and official Raspberry Pi OS release metadata are documented in [PLATFORM_COMPATIBILITY.md](PLATFORM_COMPATIBILITY.md). On 2026-12-01, the ARM64 daemon and web assets from main `8f0ce553` were staged under `/srv/pitv` for review; remote binary SHA256 matched and `pitv-daemon -h` passed. No service/browser was started and no system configuration or package changed. Clean-image install/upgrade, display/audio and runtime qualification remain NOT RUN; #56 stays open.
- #57 — [PR #83](https://github.com/zckyachmd/pitv/pull/83) defines the domains, stable codes, precedence and nine operational fixtures. `internal/state` adds validated snapshots, readiness precedence, duplicate/stale/conflict handling and operation/runtime generation guards. [PR #103](https://github.com/zckyachmd/pitv/pull/103) adds schema v1 at loopback-only `GET /api/status`; tests verify `unknown`/`awaiting_hardware`, GET-only and loopback restrictions. `go test ./...` and race each pass 155 tests; `go vet ./...`, Linux ARM64 cross-build and `git diff --check` pass. A staged candidate on z-server served the status and Home routes successfully; [evidence](evidence/status-api-z-server-2026-12-01.md) records the isolated procedure and limits. Domain adapters, remote API, TV/phone UI, CLI and adapter-backed operational fixtures remain incomplete; no hardware readiness is inferred. Keep #57 open.
- #58 — [ADR 0001](ADR/0001-local-tls-trust.md) selects a device-local CA with physical fingerprint verification for offline/private installs and an owner-provided trusted certificate option. It rejects browser warning click-through and defines iOS/Android setup and fail-closed recovery. Static policy only: no physical onboarding, wrong-host/root, expired-certificate, clock, rotation or recovery case was executed; #58 remains open.
- #11 — bounded host extraction moved the server-side provider allowlist and launch policy to `internal/providers`; `daemon.Supervisor` remains the sole owner of launch and runtime lifecycle. PR #85 recorded pre/post regression checks with 111 tests. Fresh current-main `0031927` checks passed: `go test ./...` and `go test -race ./...` each reported 149 tests, `go vet ./...`, Linux ARM64 build, `git diff --check`, and direct internal→daemon import-direction inspection passed. These are host checks. The required comparable before/after physical resource workload and broader architecture boundaries remain incomplete; keep #11 open.
- #53 — static feasibility research in [RUNTIME_CANDIDATE_RESEARCH.md](PERFORMANCE/RUNTIME_CANDIDATE_RESEARCH.md) compares browser-independent Home, Slint, WPE, Servo and mpv by upstream platform/API/license evidence. This is not a performance result. Same-device ARM64 build/runtime, provider/DRM compatibility and all resource/latency/media measures are NOT RUN; no candidate selected and #53 remains open.

## Parallel deployment and dependency reuse
R05/R11/R12/R13: #90 owns the early dependency planner, reusable compatible packages and isolated shared-host development run; #34/#37/#38/#56 integrate evidence and ownership; #44 retains dedicated physical qualification. No new implementation or hardware evidence is claimed by this planning change.
