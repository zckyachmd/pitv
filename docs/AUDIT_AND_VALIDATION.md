# PiTV — Baseline audit and validation

Date 2026-11-30. Static review of fork main, baseline revision returned by commit lookup: fbdae75485fdf7b2286f7bbfca342ff695578c04. Runtime evidence is owner-provided snapshots, not a reproduced test. No source changes, tests, physical qualification or penetration testing performed by this planning review.

## Findings and evidence
| ID | Evidence | Risk / required work |
|---|---|---|
| F01 | web/phone.html:284-323 | Serialized per-event ECDSA, pointer/scroll prioritized, unbounded discrete queue; measure and redesign. |
| F02 | daemon/main.go:220-294, 986-1015 | Blocking key calls and focus-state query; decouple, handle errors/deadlines. |
| F03 | web/spatialnav.js:22-76, 84-106 | Repeated geometry scans and DOM cursor; deterministic focus / native pointer. |
| F04 | daemon/main.go:419-435 | Focused value may include password; remove values from remote state. |
| F05 | daemon/auth.go:104-127, 237-247, 309-320 | Persistence errors ignored; durable enrollment/revocation and fail-closed tests. |
| F06 | daemon/config.go:56-76 | In-memory update precedes durable write; transactional persistence. |
| F07 | daemon/supervisor.go:367-425 | nil CDP with live browser may stall recovery; explicit state machine. |
| F08 | daemon/main.go:540-642 | Divergent launch maps; placeholder remote URLs and dispatch errors ignored. |
| F09 | daemon/config.go:192-230, 236-288; main.go:669-679, 701-870 | /24 scan assumption; loopback access is not sole authorization; restrict trusted origins and discovery. |
| F10 | SECURITY.md; daemon/tlscert.go; web/phone.html:193-196; ADR 0001 | Prototype self-signed mode is not accepted onboarding; trusted bootstrap/renewal remains open under #58/#13. |
| F11 | scripts/install.sh:25-63, 76-145, 166-195 | Implicit audio deps; unchecked toolchain download, broad groups, shell lifecycle, global config mutations. |
| F12 | daemon/supervisor.go:244-265 | Wildcard CDP origin and basic password store need threat review; no sandbox disable. |
| F13 | PI_VALIDATION.md | Upstream 2GB baseline, incomplete playback/DRM/physical input evidence. |
| F14 | repository tree | No Go unit test or CI workflow observed; existing headless verification scripts are not hardware proof. |
| F15 | web/grid.html, settings.html, phone.html | Separate UI styles and limited configuration surface; shared tokens and accessible interaction. |
| F16 | daemon/auth.go:354-414 | Pending/rate-limit map bounds and eviction need explicit resource policy. |

## Sanitized runtime evidence
Pi 4B nominal 1GB, Linux reported 906 MiB. Snapshot: Chromium PSS 246.91 MiB, SwapPSS 181.18; Go daemon 11.63/0.30; labwc 3.64/23.87; audio stack 26.97/0. Previous vmstat sample idle 97–98%, no sustained swap-in; shared host had additional services. This does not identify latency root cause. PSS/SwapPSS are proportional accounted pages, not all allocation or proof of thrashing. Audio: ALSA cards detected, both HDMI connectors disconnected at sample, root PipeWire status irrelevant to kiosk session; later audio processes observed, actual sound unverified. VC4 warning warrants investigation, not a confirmed cause. Legacy conflicting boot parameters are a finding, not proven root cause. PSI unavailable in sampled environment; report unsupported and use vmstat/page faults. Do not publish IPs, IDs, user input, credentials or raw logs.

## Required evidence per gate
- Build/test: Go unit/race, frontend tests, protocol fixtures/fuzz, ARM64 reproducible build, integration and existing verification scripts; negative tests and source references.
- Baseline: dedicated vs shared, idle/playback/playback+trackpad/rapid D-pad, PSS/SwapPSS, MemAvailable, vmstat, major faults, per-thread CPU, thermal/throttling, decode/dropped frames. Compare physical input vs remote, CDP vs uinput; camera/input-to-photon or calibrated measurement; p50/p95/p99 and sample count. No fake extrapolation.
- Security: trusted/untrusted/expired cert, QR expiry, replay, malformed/oversized frames, CSRF/Origin/Host/rebinding, provider-to-local API isolation, secret redaction, privilege boundary, revocation persists across reboot.
- Reliability: install/reinstall/uninstall/purge on disposable OS; interrupted update, invalid signature, rollback migration, write failure, disk full, power cut simulation, repeated recovery, browser hung/CDP nil, no unrelated host mutations.
- Hardware: HDMI connect/disconnect/standby, ELD and physical audio, direct ALSA vs session routing, KMS output, 720p/1080p, 24h supported workload, offline Home, keyboard-free recovery; provider matrix with unsupported/unknown explicit. Do not imply DRM success.
- Web: actual iOS Safari and Android Chrome trusted TLS, responsive controls, reconnect, configuration rollback, accessibility, no stale/duplicate/stuck inputs.
- Later mobile: actual iOS/Android development builds over authenticated Wi-Fi, parity and security; BLE only afterward, test MTU, radio coexistence, failover and revocation on devices.

## Gate rule
PRD budgets are provisional until measured. Record setup, version, sample count, raw sanitized evidence, pass/fail/blocked. No release or issue closure based solely on static review, simulation or a successful build. Any budget revision requires an ADR and rationale. Use physical TV/audio verification where required.

## Refinement v2 — expanded qualification
See [traceability](TRACEABILITY.md) and [benchmark protocol](PERFORMANCE/BENCHMARK_PROTOCOL.md) for evidence record, sample counts and timestamp methodology. Added explicit supported platform, browser versions, clock/identity, upstream migration, storage and durability test owners. #62 covers interrupted state writes/activation/power-loss simulations; physical destructive tests only on approved disposable hardware. #69 covers actual Safari/Chrome trust and accessibility. #44 requires all 59 other web tickets (including #56–#69, #53 and #75–#77), #47 requires #44, #51 requires #47, #70 requires #51. Do not infer successful provider playback, audible sound or latency from headless tests. Report missing physical evidence BLOCKED or NOT RUN. No additional runtime test was conducted during refinement.

## Roadmap v3 — merged fixes and hybrid qualification
Main 10a9ae9f includes #4–#7 implementation PRs #71/#74/#73/#72; PR-reported host tests pass, remaining physical validation open. See [execution state](EXECUTION_STATE.md) and [traceability](TRACEABILITY.md). No additional test execution in this planning update. #53 compares candidates before architecture selection; #44 requires browser-independent default Home with Chromium stopped, foreground switch/failure tests, provider compatibility and native-media feasibility/fallback plus all prior checks. No DRM/provider claim from successful rendering or headless tests.
