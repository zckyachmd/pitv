# Hybrid runtime candidate research

Issue [#53](https://github.com/zckyachmd/pitv/issues/53). Static upstream
research captured 2026-12-01. This is a feasibility screen, not a performance
comparison or engine selection. No alternative runtime candidate was installed
or benchmarked on the shared Pi.

## Candidate screen

| Candidate | Evidence found | PiTV fit and remaining unknowns |
|---|---|---|
| Chromium | Existing provider integration and browser supervisor are the only current web-provider path in this repository. Scoped #90 review installed Debian ARM64 package `1:156.0.8078.114-1~deb13u1+rpt1`; a manual kiosk process was started earlier. | Keep as the compatible web-provider runtime and start it on demand. Package provenance/version policy and runtime capability remain `UNKNOWN`; the latest check found HDMI disconnected and no Chromium kiosk process. No controlled baseline values or provider playback were measured. |
| Small native Wayland Home | A separate native local UI can satisfy browser-independent Home, but no toolkit has been selected or built for this project. | Required route for Home/settings/pairing/recovery. Compare launch-to-interactive, idle/peak PSS, input/focus behavior, maintenance, Go integration, accessibility, and package footprint on the supported image before choosing. A hand-written Wayland UI avoids framework selection but moves focus, text, accessibility, and recovery work into PiTV. |
| Slint | Upstream supports embedded Linux/Wayland and Arm Cortex-A53 class devices. Its licensing offers GPLv3, royalty-free, or commercial terms; the royalty-free terms exclude embedded systems. | Performance and Pi 4 build are unmeasured. Royalty-free is not available for an appliance UI; GPLv3 or commercial licensing would need to fit distribution while preserving PiTV's MIT notices. No license route is selected. |
| WPE WebKit / WPEPlatform | Stable 2.54 API provides Wayland, DRM/KMS, and headless integration; upstream lists 2.54.3 as stable on 2026-12-01. It lists Debian packages and a legacy Raspberry Pi 4 / Mesa-v3d / Wayland configuration; that hardware table is explicitly for pre-2.54 deployments. Upstream says EME requires an appropriately licensed DRM CDM. | Promising isolated web-runtime candidate, not a browser-independent native Home. Test target Trixie package availability, ARM64 build, Pi 4 Mesa path, process/profile isolation, provider compatibility, and permitted DRM setup. A WPE feature/API does not establish any provider or DRM support. No footprint or decode values measured. |
| Servo / servoshell | Upstream targets 64-bit Linux and publishes Linux AArch64 builds. Its October 2026 notes describe Linux ARM64 build customization for Raspberry Pi 5. The documented `servoshell` is a winit/egui demo browser; embedding APIs remain a work in progress. | Pi 4 support, 1GB resource use, provider compatibility, authentication persistence, media decode, and EME/DRM are unverified. Pi 5 ARM64 work is not evidence for Pi 4. Do not use as a provider fallback until each required capability is demonstrated. Rust is not evidence of lower memory or CPU use. |
| mpv / libmpv | Upstream documents configurable hardware-decoding backends and warns that enabling generic hardware decode can cause problems. mpv defaults to GPLv2+; an LGPLv2.1+ build excludes some features. | Candidate for authorized local/Jellyfin direct-play under #77. Actual Pi 4 decoder path, output/audio support, codec coverage, IPC/privilege boundary, and licensing of the built dependency set need validation. Never place media credentials in argv, URLs, or logs. No playback was run. |

Source evidence: [WPE platform and embedding](https://wpewebkit.org/about/faq.html),
[WPE supported hardware](https://wpewebkit.org/about/supported-hardware.html),
[WPE 2.54.3 release](https://wpewebkit.org/release/wpewebkit-2.54.3.html),
[Servo platform and embedding status](https://doc.servo.org/),
[Servo August 2026 development notes](https://servo.org/blog/2026/10/09/august-in-servo/),
[Slint embedded support](https://slint.dev/embedded),
[Slint license FAQ](https://slint.dev/faqs), and the
[mpv manual](https://mpv.io/manual/stable/) and
[upstream license policy](https://github.com/mpv-player/mpv/blob/master/Copyright).

## Interim routing recommendation

- Keep Go as the orchestration owner and keep one active foreground runtime.
- Make Home/settings/pairing/recovery independent of a running Chromium process;
  do not count WPE as native Home merely because it can render embedded pages.
- Retain Chromium for compatible providers, with its profile preserved and the
  process stopped on Home/native playback as defined by the v3 runtime contract.
- Treat WPE and Servo as experimental provider candidates. Reject a provider or
  DRM path when support is not demonstrated; do not bypass DRM, sandbox, or TLS.
- Keep native playback optional until #77 proves decoder, audio, resource,
  control, and security requirements on the target Pi. A tested secure web route
  remains the fallback where supported.
- Do not choose Slint until an acceptable embedded license route is confirmed.

This selects routing principles only. It does not choose a launcher toolkit,
web-engine replacement, media backend, or provider/DRM support matrix. Those
choices require evidence and the #75 ADR.

## Comparative measurement plan

Once a disposable Pi 4B 1GB and the supported image are available, measure each
buildable candidate on the same board, OS image, display mode, power state, and
workload. Use [BENCHMARK_PROTOCOL.md](BENCHMARK_PROTOCOL.md) and the runtime
suite in [RUNTIME_ROUTING.md](../ARCHITECTURE/RUNTIME_ROUTING.md):

1. Record exact image/hash, kernel, packages/build flags, display, storage,
   client, power/thermal state, commit, and any unsupported DRM/decode state.
2. Measure cold start to interactive and return-to-Home; idle and active
   PSS/SwapPSS, MemAvailable time series, CPU, swap/page faults, and thermal
   behavior; measure peak memory during Home↔provider/media transitions.
3. Run 720p/1080p controlled local streams and separately authorized provider
   tests. Record active decoder evidence, frame-drop deltas, audible output,
   input-to-visible latency, profile persistence, crash recovery, and owned
   process cleanup.
4. Use at least three repetitions and 200 discrete inputs per latency scenario;
   report p50/p95/p99/max, sample count and observer cost. Keep warm/cold runs
   separate. Do not compare RSS sums as whole-system memory.
5. Run no candidate that lacks an ARM64 build or violates DRM, sandbox, TLS,
   provider terms, licensing, or maintainability requirements. Record the
   blocked reason and the evidence needed to reconsider it.

## Evidence and blockers

| Claim/criterion | Evidence type | Result |
|---|---|---|
| Upstream API, platform, license and release review | Static research | Completed for the sources linked above; it does not prove a target build works. |
| Target ARM64 package/build and launcher readiness | Build/host test | NOT RUN; no isolated Pi OS Lite/Trixie ARM64 build fixture is available in this session. |
| Chromium baseline on PiTV workload | Physical | NOT RUN; Chromium is installed for scoped #90 review, but latest HDMI state is disconnected and no kiosk process is active. The previous manual UI smoke test was not a controlled workload. No idle/active resource, decode, audio, frame-drop or latency baseline exists. |
| WPE / Servo / native UI / mpv resource and media comparison | Physical | BLOCKED; requires a disposable qualified Pi 4B 1GB, display/audio setup, controlled media, and a working PiTV baseline. |
| Provider auth/profile/DRM compatibility | Provider-specific physical/integration | NOT RUN; no provider or DRM support is asserted. |

The authorized #90 shared-host review has since installed only `qrencode` and
`libqrencode4` after simulation. z-server reports Debian 13 Trixie ARM64,
Chromium `1:156.0.8078.114-1~deb13u1+rpt1`, labwc `0.20.2-1~bpo13+1`, and QR
encoder `4.1.1-2`; Chromium/labwc compatibility remains `UNKNOWN` because
supported origin/version and capability policies are not established. The
loopback Home route has returned HTTP 200, but `/ready` remains 503 outside the
daemon-managed browser path. HDMI-A-1 is currently disconnected, and no
Chromium/labwc process is active. This does not provide a workload comparison.
No comparative candidate winner is reported; #53 and #75 remain open pending
same-device evidence and the #75 ADR.

## Updated deployment prerequisite
PR #89 corrected the host inventory: Chromium executable/process observed, version/compatibility/ownership unknown. #90 permits parallel isolated shared-host development deployment and read-only compatibility discovery, without waiting for final #34. Use compatible existing Chromium; do not replace or terminate another instance. Candidate installations require scoped authorization and resource checks. Shared-host results are labeled separately from dedicated qualification. All actual comparative performance and provider claims remain pending until measured.

## Shared-host update — 2026-12-01

The disconnected-HDMI description above is historical: the owner reconnected HDMI-A-1 and the isolated Chromium/labwc kiosk was restarted. Three short shared-host samples are recorded in [UPSTREAM_BASELINE.md](UPSTREAM_BASELINE.md); they do not establish visible output or a controlled baseline. APT metadata lists arm64 mpv/libmpv2 `0.40.0-3+deb13u1` and WPE library/driver `2.48.3-1`; none was installed. Preliminary `apt-get -s --no-install-recommends` output reported 113 new packages for mpv and 50 for WPE library/driver, each with zero upgrades/removals reported. The output was truncated and pipeline status did not establish the apt exit status, so complete transactions and maintainer-script effects remain unreviewed. Package metadata reports Installed-Size 3,470 KiB for mpv and 117,488 KiB for the WPE library, excluding dependencies. These are neither installed footprint measurements nor runtime memory comparisons. No installation or engine recommendation follows.

Follow-up full simulations captured locally with the SSH command's exit status both exited 0: mpv reported 113 install actions and WPE library plus driver 50, with zero upgrades/removals in each. Captured output SHA256 values: mpv `3c0acab5cbee42e1125b9e69a1c00062d3803ecfaec90ad9c36521c71f4c8594`; WPE `7dc5c13ce976b61f39d12b86a313a8199beb898e3e7c3a4fbc80c3ecb0dfb0e2`. This verifies the simulation results, not maintainer-script effects or runtime compatibility; no packages were installed.

Three archives were downloaded without installation to `/srv/pitv/var/candidate-audit` and inspected with `dpkg-deb -I` and a payload path-name scan. The mpv `0.40.0-3+deb13u1` arm64 archive SHA256 is `ab039661c5016d96161fb9649b99cdde34ec4dfc83248ed9e42abb30318ac901`; WPE transitional driver `2.48.3-1` all-architecture archive is `64b9fc5f0795156fd818144074f036ffd649e5a5aca3e288d353bb1aa8012f15`; actual WPE WebDriver `2.48.3-1` arm64 archive is `a65d831dab3af4c142870e60ff5471e26a0a5dfb11a54d06da61b3f6f0b2bb30`. Their control archives list no maintainer scripts and the scan found no systemd/init.d/dbus/polkit payload paths. The transitional driver depends on the actual WebDriver, which requires the matching WPE library. These observations cover only these archives; dependencies, triggers, sandbox, codecs, provider compatibility and performance remain unverified.

## Local ARM64 container feasibility

On a local Linux ARM64 Docker server, disposable Debian 13.8 containers used image digest `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`, no host mounts and no published ports. `mpv --version` succeeded after package installation (mpv 0.40.0); this did not play media. WPE WebDriver 2.48.3-1 installed and its loopback `/status` returned `ready: true` with no sessions. A request for a `MiniBrowser` session failed HTTP 500 because `MiniBrowser` was not found. Debian package search identified Cog 0.18.4-1+b1 as a WPE browser; `cog --version` succeeded but emitted a GLib `g_object_unref` assertion. Its package includes DRM, Wayland and headless modules. With no display and no `XDG_RUNTIME_DIR`, a bounded default `cog about:blank` startup failed (exit 133) because bubblewrap could not create a namespace in the container. No sandbox bypass was used. These are container feasibility results only: no rendered session, Pi GPU, audio, media, DRM, provider, resource comparison or physical readiness is established. See [issue #53](https://github.com/zckyachmd/pitv/issues/53) for command-level observations.
