# PiTV execution checkpoint — roadmap v3

Repository evidence snapshot, not a replacement for GitHub issues. GitHub issue state and current main are authoritative. Planning admission remains satisfied; do not require a historic PR review or a new planning PR.

Implementation baseline inspected: main `8f0ce553c70661c540e3b9f28fccf885053c5a1c` (2026-12-01).

| Issue | Integration evidence | State / remaining |
|---|---|---|
| #3 | `scripts/benchmark-inventory.sh`, physical sample recorded in [UPSTREAM_BASELINE.md](PERFORMANCE/UPSTREAM_BASELINE.md) | Reopened after GitHub closure conflicted with evidence. Partial: z-server inventory only; workloads, playback, display/audio, latency, repeats and profile qualification remain NOT RUN. |
| #4 | PR #71, commit 81f7ca3c; current integrated `go test`, race, vet, ARM64 build and 11/11 headless input checks | Host integration verified. OS-managed autofill, Pi/mobile qualification and physical display remain pending. |
| #5 | PR #74, commit 1625bd21; current integrated Go and race suite | Host persistence/fault tests verified. Real power interruption and recovery-marker failure remain pending. |
| #6 | PR #73, commit 0c1ff835; current integrated Go and race suite | Host Jellyfin config persistence verified. Power interruption and broader #27 engine remain pending. |
| #7 | PR #72, commit a08b2da2; current integrated Go suite and 4/4 recovery verifier | Host recovery verified. Physical Pi timing remains pending; reuse recovery in #76. |
| #8 | [PR #80](https://github.com/zckyachmd/pitv/pull/80), merge `8978526`; 102 Go/race tests, vet, ARM64 build, 11/11 input and 14/14 security checks | Closed after host acceptance. Provider playback and physical Pi behavior not claimed. |
| #9 | PR #78, merge `c8e7231`; 82 Go/race tests, vet, ARM64 build, verifier suites and review | Closed after verified host acceptance. See GitHub #9 and PR #78. |
| #10 | [PR #81](https://github.com/zckyachmd/pitv/pull/81), merge `960b98a`; pinned CI, toolchains, dependency/license checks, ARM64 installer preflight and host browser suites | Closed after both GitHub Actions jobs passed. Host fixtures only; physical hardware remains separate under #3/#44. |
| #53 | Current work: static runtime candidate screen in [RUNTIME_CANDIDATE_RESEARCH.md](PERFORMANCE/RUNTIME_CANDIDATE_RESEARCH.md) | Host research only. Physical comparative measurements are blocked by the absent PiTV/Chromium workload and disposable target fixture; no performance winner selected. |
| #56 | [PR #82](https://github.com/zckyachmd/pitv/pull/82), merge `5784ec7`; platform matrix, Debian 13 Trixie ARM64 preflight and one-accepted/three-rejected fixtures. On 2026-12-01, staged the ARM64 daemon and web assets from this baseline under `/srv/pitv/releases/8f0ce553` on z-server; `/srv/pitv/current` points to it. ELF check, remote daemon SHA256 (`0db10dbc667f832a1bb6f5bcc8e606045f52186767b94ec3513fe3be41b8e638`) and `pitv-daemon -h` passed. | Partial: explicitly authorized prefix-only staging on the existing shared host; no PiTV service or Chromium was started and no packages/system configuration were changed. This is not a clean-image installer/upgrade test. Clean-image install/upgrade, exact target package inventory, display/audio and dedicated profile remain NOT RUN. Issue stays open. |
| #57 | [PR #83](https://github.com/zckyachmd/pitv/pull/83), merge `4ddde87`, plus state-kernel commit `1e88b3e` | Host kernel unit/race tests, ordering, conflict and readiness checks pass. No runtime adapters, status API, TV/phone UI or CLI consumes it yet; operational fixtures and integration remain open. |
| #11 | [PR #85](https://github.com/zckyachmd/pitv/pull/85), merged as `2bdea55`; provider policy extracted with TV/remote launch regression coverage | Host integration verified. Benchmark comparison and remaining module boundaries/architecture checks remain; issue open. |
| #58 | [ADR 0001](ADR/0001-local-tls-trust.md) records verified local-CA bootstrap and owner-certificate mode; warning bypass is rejected | Host design only. iOS/Android setup, hostname/clock/expiry failures, rotation and recovery are NOT RUN; issue open. |

Keep #4–#7 open until their remaining criteria are genuinely satisfied. Do not reimplement merged changes. Host test results are not physical acceptance. No release gate is accepted.

## Next execution sequence
1. #53 static candidate research is merged; same-device comparisons remain blocked. #11 provider extraction from PR #85 is merged, while its benchmark and broader boundary checks remain open. #57 has a tested state kernel; implement its status consumers without inferring unmeasured hardware. A prefix-only staging install is authorized on z-server for parallel review; clean-image install and any system-level installation tests still require a disposable supported Pi image.
2. Resume #3 only when the approved upstream runtime, display, input client, controlled media and latency observation setup are available. Preserve existing services; do not run the installer or stop components on z-server. The authorized `/srv/pitv` staging prefix is the exception and has no service/process activation.
3. #11 module boundaries; #12 protocol, #58/#65 TLS/identity, #14/#16/#17 security/input in dependency order. Integrated foundations #4–#7 can admit safe dependent host implementation if verified contract and risk assessment permit; no final physical acceptance waiver.
4. #53 candidate evidence → #75 runtime ADR → #76 manager → #22 browser-independent launcher. #23 provider-only Chromium optimization, #24 memory policy and #77 native media evaluation/integration; coordinate work per execution plan. Do not build a second supervisor or replace Chromium wholesale.
5. #44 verifies all 60 v0.1 issues including integrated but verification-pending foundations. #47 then #51 then #70. Optional #52 and #54 are not blockers.

PRs #84 and #85 merged after the earlier evidence snapshot; local `main` is now fast-forwarded to current `origin/main`. Existing pre-sync local work is preserved in `stash@{0}` and has not been reapplied; inspect before using it.
