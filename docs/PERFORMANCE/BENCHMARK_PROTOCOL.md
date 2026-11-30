# Performance benchmark protocol

Target Raspberry Pi 4B 1GB ARM64, dedicated baseline; shared-host results separate. #3 records untouched upstream before modifications; #44 qualifies integrated web MVP; #47 and #51 compare later releases. No benchmark claims from this document.

## Reproducibility
Record Pi model, RAM usable, OS/kernel, package/browser versions, storage, display resolution/refresh, power/thermal state, network transport/band and client/browser, workload/stream codec, duration, warm/cold and commit. Report actual supported vs unknown DRM/decode. Run idle, playback, playback+trackpad, rapid D-pad, slow management concurrent with input, reconnect, recovery and pressure. Minimum proposed 3 repetitions and 200 discrete events per latency scenario; note exceptions and sample counts. Use controlled local known media fixture for repeatability and separate actual provider tests. Do not stop unrelated services or alter baseline; destructive testing only on disposable approved rig.

## Measurement
PSS/SwapPSS from smaps_rollup, per-thread CPU using interval sampling (percent of one core), MemAvailable and system used = MemTotal - MemAvailable; vmstat interval swap/page faults, storage writes, decoder/frame drops and temperature/throttling. PSI optional; report unsupported, not zero. Capture input T0 client event, T1 send, T2 server receipt, T3 backend dispatch and T4 visible response. Use monotonic timestamps on same host; cross-host only calibrated clock or external camera. Report p50/p95/p99, max, sample count, queue depth, loss/duplicate/stuck keys and observer overhead. Compare physical mouse, existing CDP and uinput. Record baseline and delta, not RSS sums as actual memory.

## Proposed budgets (not measured results)
| Metric | Target |
|---|---|
| Daemon idle / active PSS | <=15 / <=30 MiB |
| Incremental health PSS | <=5 MiB |
| Daemon idle CPU | <=1% of one core |
| System idle used | <=450 MiB (MemTotal-MemAvailable) |
| Playback MemAvailable | >=128 MiB, report min and time series |
| Remote-to-dispatch p95 | <=15 ms (T0/T1 definition finalized by #3; also report T2–T3 separately) |
| Input-to-visible p95 / p99 | <=50 / <=100 ms |
| Pointer updates | target 60 Hz, report actual client and dispatch rates |
| Discrete loss/duplicate/stuck keys | zero in defined normal and recovery tests |
| Video drops | proposed <=1% for defined supported stream |
| Audio hotplug / reconnect / browser recovery | proposed <=5s / <=2s / <=5s, define start/end and failures |
| Cold boot | proposed <=30s, power-on to usable Home |
| Soak | 24h supported workload, zero OOM, no sustained unbounded growth |

Budget is provisional; require evidence-backed ADR and owner review for adjustments. Failure or unavailable hardware is BLOCKED, not PASS. Never weaken security to meet performance. Record results and raw sanitized traces in a versioned evidence location; do not expose credentials, IPs or input content.

## Hybrid runtime comparative suite (v3)
#53 before #75/#76/#22: same Pi, same display mode/refresh, OS and workload; compare existing Chromium launcher, viable independent launcher/toolkits, native media, WPE and Servo where buildable. Record candidate build/compatibility/DRM/security/license status; unavailable candidates explicit. Measure Home with no Chromium process, cold launch to interactive, time to Home, idle/peak PSS/SwapPSS/MemAvailable and CPU, 720p/1080p actual decode/frame drops/audio, input latency and repeated transitions. Record warm vs cold separately, process cleanup and retained browser profile. Include simultaneous transition peak, no orphan heavy engines, no OOM, 24h supported workload. Keep prior numerical budgets provisional; do not assert alternate engine is lighter without evidence. #44 validates integrated runtime and all original acceptance gates.
