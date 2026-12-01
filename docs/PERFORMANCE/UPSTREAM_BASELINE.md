# Upstream runtime baseline

Issue [#3](https://github.com/zckyachmd/pitv/issues/3). Status **PARTIAL; workload baseline blocked** as of 2026-12-01. A read-only physical inventory succeeded over the existing `z-server` SSH alias. The Pi has no PiTV service or Chromium installation/process, so the required application workloads, display observations and input-to-visible measurements could not run. No Pi files, packages, services or settings were changed.

## Physical inventory — 2026-12-01

Test type: physical, read-only inventory on the existing owner-managed host. Profile classification (dedicated/shared), attached display, power, storage medium and client setup were not established. The ten-second sample used the collector below. Values are inventory observations only, not performance acceptance evidence.

| Measure | Observed |
|---|---|
| Board | Raspberry Pi 4 Model B Rev 1.1 |
| Kernel / userspace | `6.18.60+rpt-rpi-v8`, `aarch64`; Debian 13.8 (`trixie`), ARM64 packages |
| Queried packages | `systemd 257.13-1~deb13u1`; Chromium, labwc, PipeWire, WirePlumber and NetworkManager were not listed by the installed-package query |
| Memory | `MemTotal` 977,592 KiB; `MemAvailable` 907,780 → 911,812 KiB over 10.02 s |
| Swap | 1,120,252 KiB total; no swap-in/out during sample |
| Other VM counters | 68 KiB paged in, 0 paged out, 1 major fault, 0 OOM kills |
| PSI / thermal | Memory PSI available and idle in sample; 43,329 m°C; `vcgencmd get_throttled` returned `0x0` |
| Root filesystem | ext4, read/write; 61,060,964 KiB total, 2,144,952 KiB used, 58,268,404 KiB available |
| PiTV / browser | `pitv.service` not found; expected daemon/state paths absent; Chromium package/process and playback endpoint not observed |
| Host context | 5 running systemd services; no service names or unrelated process identities recorded |

The collector reported `media=unavailable`, kiosk audio session `not_observed`, and no HDMI connector sample. A missing endpoint, device node, or package observation does not prove the device lacks hardware capability. This host sample is not a dedicated upstream baseline and cannot be compared with proposed budgets.

Exact commands and collector output were reviewed in the execution session. The SSH route is currently reachable; the remaining blocker is the missing, authorized upstream workload setup and physical measurement equipment, not SSH connectivity.

## Runtime sample

Run as the authorized SSH account. Use an authorized kiosk-user session when available to inspect kiosk audio socket reachability. Capture on the development host so the Pi needs no stored script or benchmark output.

```sh
ssh -o BatchMode=yes -o ConnectTimeout=10 z-server sh -s -- 10 \
  < scripts/benchmark-inventory.sh
```

The argument is the requested sampling delay in seconds. The output reports actual elapsed monotonic host time. It includes model, kernel, OS and relevant installed packages, PiTV service and path presence, overall memory and virtual-memory counters, root filesystem state, PSI, thermal throttling, HDMI connector status, and CPU and major faults for visible PiTV, Chromium, labwc and audio processes and threads. Process counters exclude identity numbers and group the expected processes by name. A process or thread that starts or exits during a sample has no interval CPU result. PSS and SwapPSS sum only readable `smaps_rollup` entries and report that coverage. Preserve `unavailable` when access is restricted. A device node, detected sound card, or reachable PipeWire socket does not qualify decoding, display, or audio by itself.

Visible process totals and the systemd running-service count provide shared-host context without listing unrelated work. If unrelated Chromium or audio processes are present, the group figures include them. Record the profile and any such differences before comparing results.

When `curl`, `jq`, and the existing loopback media endpoint are available, the collector emits only allowlisted decoder properties and numeric frame counters. Run at the start and end of the same playback session to get the frame counter deltas. Keep player, resolution, codec and stream constant between samples. The media query runs after CPU sampling. Do not save the original CDP payload, process arguments, usernames, addresses, or media URLs with the evidence.

## Physical procedure

1. Record the Pi 4B 1GB board, usable RAM, OS image, kernel, package versions, installed PiTV revision and display mode. Label the profile `dedicated` or `shared`. Record storage, power, thermal conditions, network band, client OS/browser version, playback fixture and codec. On a shared host keep unrelated workloads running and record aggregate load separately.
2. Use the same controlled local stream, display mode and test duration for idle Home, playback, playback with trackpad, and rapid D-pad. Repeat each case at least three times, keeping warm and cold runs explicit. Collect repeated interval samples so a single `MemAvailable` snapshot cannot become a playback minimum or idle budget result. Use the same settings and method for the later optimized run.
3. For each latency scenario capture at least 200 discrete actions and use a fixed, visibly changing local UI fixture. Use a camera that simultaneously sees input and screen response, state the frame rate and timing resolution, and report p50, p95, p99, max, omissions and sample count. Compare physical mouse/keyboard with the web remote. Record runtime receipt-to-dispatch only where same-host monotonic instrumentation exists. Record client and network stages separately where calibrated evidence exists.
4. Record renderer evidence of an active decoder and deltas for total/dropped frames while video runs. Confirm actual screen response and audible sound at the TV. Endpoint counters and process output do not establish those observations.
5. Report PASS, FAIL, or NOT RUN per criterion with versions, run conditions and method. Treat leftover uncertainties as unknown rather than attributing bottlenecks to swap occupancy or absent PSI. No rollback applies to the collector because it does not change Pi state.

Collector validation passed `sh -n scripts/benchmark-inventory.sh`, `shellcheck scripts/benchmark-inventory.sh`, and macOS checks for invalid usage and the unsupported-host exit. Synthetic development-host fixtures verified the exported arithmetic, PID reuse handling, partial PSS coverage, decoder metadata filtering, and omission of identifiers and sensitive properties. Physical workload runs, repeated samples, end-to-end percentiles, decoder/frame deltas, audible output and dedicated-profile qualification are **NOT RUN**. See the [benchmark protocol](BENCHMARK_PROTOCOL.md) for acceptance budgets and comparable measurements.

## Subsequent inventory correction
PR #89 observed /usr/bin/chromium and an existing Chromium process on z-server after the original read-only snapshot above. Exact package compatibility and ownership remain unverified. PR #88 staged a PiTV ARM64 development artifact under /srv/pitv but did not activate a runtime. #90 now owns dependency reuse and isolated authorized workload setup. The initial inventory remains historical, not a current absence claim. Label new samples by exact revision and shared/dedicated profile; never relabel a current dev build as untouched upstream. Physical display/audio/latency acceptance remains pending.

## Shared-host PiTV idle samples — 2026-12-01 (n=3)

Test type: physical, read-only samples on the shared z-server after the PiTV daemon was staged under `/srv/pitv`. Three separate 10.03–10.04-second intervals were collected with the same collector. The host was idle from PiTV's perspective: the daemon was active, while Chromium/labwc were absent and both HDMI connectors were disconnected. This is not the untouched upstream baseline, a playback workload, or performance acceptance evidence. Active release: `/srv/pitv/releases/06ba4597`; local roadmap main at collection: `0f22c1c`.

| Measure | Observed |
|---|---|
| Host | Raspberry Pi 4 Model B Rev 1.1; Debian 13 ARM64; kernel `6.18.60+rpt-rpi-v8` |
| Sample interval / process context | 10.04 s; 131 visible host processes; 11 running systemd services; `pitv.service` not found because the shared-host daemon is manually run under `pitv-dev` |
| PiTV daemon | PSS 12,248 KiB; SwapPSS 0 KiB; process CPU 0.20% of one core for the sample; major faults 0 |
| System memory | `MemTotal` 978,360 KiB; `MemAvailable` 763,964 → 766,936 KiB; system used 214,396 → 211,424 KiB |
| Swap / VM | SwapFree 1,570,584 → 1,570,592 KiB; swap-in +2 KiB; swap-out 0 KiB; OOM delta 0 |
| Thermal / throttling | 42,842 m°C; `vcgencmd get_throttled` = `0x0` |
| Display / audio | HDMI-A-1 and HDMI-A-2 disconnected; zero enumerated ALSA HDMI playback devices; kiosk audio session not observed |
| Media | unavailable; loopback port 8090 was confirmed unoccupied before running the collector |

Command: `ssh -o BatchMode=yes -o ConnectTimeout=8 z-server sh -s -- 10 < scripts/benchmark-inventory.sh`, after confirming port 8090 was free before each run. The collector is read-only. Even three short samples on a shared host cannot establish a budget, representative idle distribution, playback minimum, latency, or device-only memory use. No browser launch, media playback, display rendering, audio, phone control or workload occurred; #3 remains open.

Repeat summary (each row is one separately collected interval):

| Run | Interval | Daemon PSS / CPU | MemAvailable start → end | System used start → end | Swap-in / swap-out / OOM deltas | Temperature |
|---|---:|---:|---:|---:|---:|---:|
| 1 | 10.04 s | 12,248 KiB / 0.20% | 763,964 → 766,936 KiB | 214,396 → 211,424 KiB | +2 KiB / 0 / 0 | 42,842 m°C |
| 2 | 10.03 s | 12,088 KiB / 0.40% | 764,776 → 767,420 KiB | 213,584 → 210,940 KiB | 0 / 0 / 0 | 42,355 m°C |
| 3 | 10.04 s | 12,088 KiB / 0.40% | 764,604 → 767,444 KiB | 213,756 → 210,916 KiB | +1 KiB / 0 / 0 | 43,816 m°C |

Across these three short intervals, daemon PSS ranged from 12,088 to 12,248 KiB and observed CPU from 0.20% to 0.40% of one core. `MemAvailable` increased during each interval. These are shared-host point samples, not a representative idle distribution or a performance pass. All runs reported `vcgencmd get_throttled` = `0x0`; HDMI-A-1/A-2 stayed disconnected and no audio session, decoder or media stream was observed.

## Reconnected HDMI kiosk sample — 2026-12-01

One read-only `ssh z-server 'sh -s -- 10' < scripts/benchmark-inventory.sh` interval ran with the owner-requested PiTV kiosk and HDMI-A-1 connected. Pi 4B Rev 1.1, Debian 13 ARM64, kernel `6.18.60+rpt-rpi-v8`, Chromium `1:156.0.8078.114-1~deb13u1+rpt1`, labwc `0.20.2-1~bpo13+1`; release `06ba4597`. Over 10.29 seconds, MemAvailable was 475,624 → 477,100 KiB; system used 502,736 → 501,260 KiB. At the final snapshot, PSS was 11,784 KiB for the daemon (one process), 51,719 KiB for labwc (one), and 458,166 KiB across 11 observed Chromium processes; SwapPSS was zero for these processes. Daemon CPU was 0.58% of one core; swap-in, swap-out and OOM deltas were zero, major faults increased by one system-wide, temperature was 45,277 m°C and throttling `0x0`.

This is one shared-host sample with uncontrolled background activity, not an untouched upstream baseline, repeated comparison, or acceptance result. PSS totals are scoped to observed processes and are not total system memory. Actual display rendering, audio, media, frame drops and input latency were not independently observed. Repeat controlled workloads and candidate comparisons remain required for #3 and #53.

Two additional independent 10.29-second intervals used the same collector while HDMI-A-1 remained connected and kiosk processes remained present. Run 2: daemon PSS 11,760 KiB / 0.49% one core; labwc 51,719 KiB; 11 Chromium processes 458,561 KiB; MemAvailable 473,576 → 473,024 KiB; system used 504,784 → 505,336 KiB; swap-in +8, swap-out 0, major faults +32, OOM 0; temperature 45,277 m°C. Run 3: daemon 11,812 KiB / 0.49%; labwc 51,719 KiB; 11 Chromium processes 458,719 KiB; MemAvailable 473,548 → 475,136 KiB; system used 504,812 → 503,224 KiB; swap-in +17, swap-out 0, major faults +20, OOM 0; temperature 45,764 m°C. Both reported zero process SwapPSS and throttling `0x0`. VM counters are system-wide; background activity is not attributed to PiTV. These short shared-host repetitions do not qualify the full benchmark or prove displayed content.
