# Hybrid runtime routing — roadmap v3

Status: owner-directed target architecture; toolkit, browser and media backend selection pending evidence. This document supersedes v2 assumptions that Chromium hosts every TV screen. Web MVP still means the phone remote is a web app served by Go over trusted HTTPS/WSS; it does not require the TV launcher to use a browser.

## Runtime contract
Go daemon remains the single appliance orchestration owner. Runtime manager owns one active foreground display/input route: local launcher, native media (if qualified), compatible web provider. A lightweight native/local launcher is the default Home, settings, pairing and recovery surface. It must start and remain usable without a running Chromium process or internet. The phone remote and administrator web UI remain static assets served by Go. Reuse shared configuration, state, identity, design tokens and input contracts; do not fork business logic.

| Activity | Default routing policy |
|---|---|
| Home / settings / pairing / device health | Browser-independent lightweight launcher; no required Chromium |
| Local/authorized Jellyfin direct-play media | Native playback backend only where #77 demonstrates feasibility; otherwise explicit tested web fallback |
| YouTube / Spotify / Netflix / generic sites | Compatible web backend; Chromium retained until another engine is qualified for that provider |
| Experimental embedded web | Servo or WPE only in isolated feasibility/qualified opt-in route; not mandatory production dependencies |

No promise of any provider or DRM support. No DRM bypass, credential extraction, unofficial downloader or arbitrary executables. Do not assume Servo is lighter because of Rust. Keep Go core and existing browser supervisor fixes. #53 measures candidate toolkit/engine/player, #75 selects architecture via ADR, #76 implements common runtime lifecycle, #22 implements default lightweight launcher, #77 implements native media if supported. An evidence-backed rejection of an alternate engine/native player is valid; browser-independent default Home remains required. If no candidate meets security/performance, block gate and report alternatives rather than silently revert to Chromium-only appliance.

## Lifecycle and security
- Explicit runtime identity, generation, desired/actual state, capabilities, owner process group and foreground/input lease. Typed start/stop/health/input/restore contracts; no external raw CDP exposed.
- Serialize launch/Home/switch operations; invalidate stale commands, release held keys, stop old runtime and reap owned processes; avoid overlapping heavy engines on 1GB. Start target, verify readiness, route input, publish state. Timeout/failure returns to independently usable Home or explicit safe recovery; no unbounded retries.
- Stop Chromium when entering default Home or native media. Preserve compatible profile/auth state on disk with restricted access; no hidden warm process by default. Measure cold start vs memory savings, peak transition footprint and reaping. A temporary old-browser fallback may be explicitly selected for recovery, never counted as the normal Home acceptance path.
- Kiosk seat isolation, unprivileged Go and runtime children, no arbitrary shell/flags, validated provider IDs/URLs. Native media credentials scoped and never in argv/logs or exposed to UI. No security downgrade on fallback. Keep browser sandbox/TLS validation.
- Doctor distinguishes intentionally stopped browser from failure of an active required backend. Health checks and systemd cooperate with one lifecycle owner; no restart of inactive engines. Installer provisions only selected/required runtime dependencies; experiments isolated and opt-in.

## Evidence and acceptance
#53 compares Chromium baseline, viable lightweight launcher, native media and candidate web engines on same Pi 4B 1GB. Record buildability, OS/deps/licensing, security, PSS/SwapPSS/MemAvailable, idle CPU, cold startup, decoder/frame drops/audio, input-to-visible, process cleanup and peak transition memory; explicit unavailable candidates and limitations. Use approved benchmark protocol. No physical claim from host mocks.
#44 validates default Home without Chromium, native/web route switches, failed launch, return to Home after browser crash, repeated switches, no OOM/orphans/stuck inputs, physical TV and actual client behavior, 24h supported workload and all previous security/lifecycle budgets. Native Wi-Fi #47 and BLE #51 remain unchanged and gated. No native phone or BLE work in web MVP.
