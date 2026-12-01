# PiTV — Product Requirements Document

Status: owner-approved scope; implementation and hardware acceptance pending. Date: 2026-11-30.
Tracking: [roadmap #2](https://github.com/zckyachmd/pitv/issues/2). See [system design](SYSTEM_DESIGN.md), [audit and qualification](AUDIT_AND_VALIDATION.md), [execution index](EXECUTION_PLAN.md).
This is the fork's target specification, not a claim about existing upstream features.

## Product
A local, browser-based TV appliance for resource-constrained Linux devices. Primary supported hardware is Raspberry Pi 4B 1GB (ARM64 Raspberry Pi OS Lite); no requirement to buy larger RAM. User can install, control, configure, diagnose, repair, update and uninstall without compiling on the Pi. Normal TV use is keyboard-free after provisioning. Dedicated appliance is the qualification baseline; shared host is best-effort with explicit ownership boundaries.

## Release scope
| Release | Required | Excluded / admission |
|---|---|---|
| v0.1 web MVP | Go daemon, hybrid runtime/labwc, browser-independent Home, on-demand compatible web engines, low-latency web remote and native input, trusted HTTPS/WSS, launcher and complete operational settings, DNS/privacy, audio/display recovery, lifecycle CLI, Doctor/safe fixes, physical acceptance | No native mobile, BLE, custom browser, DNS server, cloud control |
| v0.2 mobile MVP | React Native TypeScript iOS/Android development builds, secure LAN Wi-Fi, equivalent remote/config/health workflows, platform permission handling and physical tests | Admit only after v0.1 accepted; no BLE yet |
| v0.3 BLE | BlueZ GATT, secure BLE sessions, shared identity/revocation, BLE preferred subject to measured performance, Wi-Fi fallback, no duplicate input | Admit only after v0.2 accepted |
| v1.0 | Release qualification, supported device/provider matrix and operations docs | No guarantee for unsupported DRM/device spoofing |

Optional post-MVP: BLE Wi-Fi provisioning, HDMI-CEC, flashable image. Comparative runtime research and hybrid routing are v0.1; native media/alternate web engines ship only where qualified. No microservices, external DB, Redis or Node runtime on Pi.

## User journeys
1. Obtain verified installer/ARM64 release; select dedicated/shared profile, see dry-run plan, install, establish trusted TLS, pair via physically displayed short-lived QR, use web remote.
2. Navigate TV with D-pad and trackpad; Home remains available during provider failure; keyboard for login/search without exposing field contents; change sensitivity, key repeat, scrolling, volume and app.
3. Configure TV or authenticated admin web settings; see effective value, capability, status, restart requirement; preview changes and confirm network/DNS/display/TLS before timeout.
4. Diagnose failed audio/display, run safe repair, verify results, view actionable status; use local CLI even if daemon fails.
5. Update signed release, verify readiness and rollback on failure; uninstall preserving data by default; explicit purge with confirmation.
6. Recover after power loss, browser hang, lost controller, expired certificate or failed settings change using local admin/recovery path.

## Functional requirements
| ID | Requirement |
|---|---|
| R01 | Versioned Go control API; bounded input queue separate from slow control work; native uinput pointer/keyboard with CDP browser operations and safe fallback. |
| R02 | Responsive web remote, low-latency gestures, haptic only when browser supports, cancellation/release, reconnect, input mode switching; PWA optional and must not cache secrets. |
| R03 | Deterministic 10-foot launcher focus, offline Home, focus restoration, shared tokens, accessible web controls, reduced motion, provider states and recovery. |
| R04 | HTTPS/WSS trusted certificate; private CA explicitly trusted out of band or custom publicly trusted cert; no warning bypass, no plaintext control, secure pairing and scoped authorization, expiry/rotation/revocation. |
| R05 | Hardware-aware hybrid runtime, browser-independent default Home, one active foreground route, Chromium only for required web providers, verified hardware decoding and measured profiles, no sandbox weakening. |
| R06 | Unified provider catalog and launch pipeline; YouTube Leanback best-effort with standard fallback; report actual capabilities and DRM limitations. |
| R07 | HDMI/ELD, kiosk-user audio session, sink selection, mute/volume/test sound, standby/hotplug recovery. |
| R08 | Typed config schema, desired/effective state, versioned persistence, safe apply/verify/rollback, concurrency and migration. |
| R09 | Settings: general (name/locale/timezone/startup), network (DHCP/static/Wi-Fi/Ethernet/mDNS), DNS (system/custom/filtering/DoH), display (resolution/refresh/scaling), audio (sink/volume/mute), input (sensitivity/repeat/scroll), applications (enable/reorder/favorites/validated custom entries), browser (supported codec/cache/UA policy), performance, security, appearance/accessibility, diagnostics, logs, system backup/update/restart. Unsupported capabilities explicitly disabled. |
| R10 | DNS consumer only; browser vs device scope; presets/custom resolvers including external AdGuard/Pi-hole; strict encrypted mode cannot silently downgrade; connectivity test, confirm and rollback; DNS filtering does not guarantee YouTube ad removal. |
| R11 | CLI install/uninstall/update/rollback/start/stop/restart/status/doctor/fix/config/backup/restore/benchmark/logs/support-bundle/version/help, on-demand; JSON output where appropriate, dry-run, actionable exit codes. |
| R12 | Verified prebuilt ARM64 artifacts, installation ownership manifest, dedicated/shared profiles, idempotence, signed updates, staged activation, state rollback, explicit purge; no unrelated services or arbitrary shell from UI. |
| R13 | Doctor checks actual readiness vs installation, safe repair plan and verification, bounded event-driven health monitor, cooldown/circuit breaker, sanitized support bundle, safe mode. |
| R14 | Offline use of Home and local remote; keyboard-free initial pairing with local emergency recovery; maintain admin/controller distinction. |
| R15 | Automated tests and physical hardware acceptance, measurable budgets, privacy-safe evidence, versioned documentation and upstream MIT notices. |

## Nonfunctional budgets (proposed, pending baseline)
Daemon idle PSS <=15 MiB; active <=30 MiB; health incremental <=5 MiB; system idle used <=450 MiB (define measurement); playback MemAvailable >=128 MiB in supported workloads. Remote-to-dispatch p95 <=15ms; input-to-visible p95 <=50ms, p99 <=100ms; pointer target 60Hz; no lost discrete inputs in defined normal test, duplicate clicks, stuck keys or OOM. Boot target <=30s; 24h stability. Record hardware, OS, browser, network, resolution, workload, sample size and percentiles. Any adjustment requires evidence/ADR; do not claim unsupported provider success.

## Scope control
Prioritize correctness, measurable latency and memory, security and maintainability over feature count. Preserve upstream license and history; do not rewrite Go without benchmark. Do not auto-modify global network, boot, unrelated services or purge data; approval and rollback boundaries apply. No insecure fallback. Release blocked until acceptance evidence exists.

## Refinement v2 — release requirements clarification
The [execution plan](EXECUTION_PLAN.md) and [traceability](TRACEABILITY.md) supersede the previous ticket index. Web MVP now includes 60 focused tickets, including supported platform matrix (#56), state model (#57), TLS trust ADR (#58), first-run onboarding (#59), controller lease (#60), upstream migration (#61), durability tests (#62), storage policy (#63), configuration slices (#64/#66–#68), identity/clock (#65) and mobile browser qualification (#69). No new mobile or BLE scope in v0.1. #44 must accept every mandatory web requirement before native Wi-Fi #45–#47, then BLE #48–#51, then v1.0 gate #70. Optional #52 and #54 are non-blocking; #53 is early v0.1 research, #75–#77 implement hybrid routing. Use [benchmark protocol](PERFORMANCE/BENCHMARK_PROTOCOL.md) for measurement definitions and proposed additional budgets. Private CA trust bootstrap, release key management and other unresolved implementation choices require ADR and proof; not already approved implementations. Upstream migration must preserve compatible state and avoid unrelated shared-host mutations. All support claims require actual evidence.

## Roadmap v3 — hybrid runtime (owner-directed)
See [runtime routing contract](ARCHITECTURE/RUNTIME_ROUTING.md). Default TV Home, local settings, pairing and recovery must not require a running Chromium process. The secure phone web remote remains HTTPS/WSS for v0.1. #53 compares native launcher, media player, Servo and WPE where feasible; #75 decides runtime/toolkit via evidence-backed ADR; #76 owns exclusive runtime lifecycle; #22 implements local launcher; #77 qualifies native local/authorized media route or records evidence-backed fallback. Chromium stays for compatible web providers, with alternatives admitted per provider only after compatibility/security tests. #44 requires all 60 web issues, including #53/#75–#77 and previous physical acceptance budgets. No forced Servo migration, no native-phone/BLE admission changes. Cold-start cost and peak transition memory must be measured. Do not silently revert to Chromium-only default Home if feasibility fails.

## Development deployment clarification
#90 adds an early shared-host dependency compatibility/reuse and isolated development deployment slice to v0.1 (now 61 focused issues). Compatible existing packages must not be treated as conflicts or reinstalled by default. Production installer #34 consumes this work; final #44 and subsequent release gates remain unchanged in rigor. See [shared-host development](OPERATIONS/SHARED_HOST_DEVELOPMENT.md).
