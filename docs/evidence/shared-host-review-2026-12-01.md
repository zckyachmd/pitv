# z-server PiTV review deployment — 2026-12-01

This is shared-host development evidence for issue #90, not physical appliance or release qualification.

## Artifact and deployment

- Source: `main` commit `10ab46e6b69117099ab8696b35f5809aa1015274`.
- Build: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-buildid=' -o /private/tmp/pitv-daemon-arm64 ./daemon`.
- ELF: 64-bit little-endian ARM AArch64, statically linked; `scripts/check-arm64-elf.sh` passed.
- Daemon SHA-256: `4b3f0de0f91b8084091c6c80c692cb61261e0803e32583908a046ca52295a3df`.
- Release: `/srv/pitv/releases/10ab46e6`; active symlink `/srv/pitv/current`; rollback target `/srv/pitv/previous` -> `/srv/pitv/releases/8f0ce553`.
- The archive hash matched local and remote (`19ce15e7c886db04aca1fba2ecbc847fb0e71306d5af1abdd572785da3873882`).
- Dedicated account `pitv-dev` (uid 980, `/usr/sbin/nologin`); mutable files are under `/srv/pitv/var/10ab46e6`, mode 0700. Release assets remain root-owned/read-only to the service identity.
- Manual daemon process PID 4139 was observed as `pitv-dev`; `/proc/4139/exe` resolved to `/srv/pitv/releases/10ab46e6/bin/pitv-daemon`.
- The owner requested direct kiosk review. HDMI-A-1 reports connected. `labwc` PID 4759 and Chromium PID 5632 were observed as `pitv-dev` with `/usr/bin/labwc` and `/usr/lib/chromium/chromium` executables. Their temporary supplemental `video`/`render` groups were set per-process; account groups were not changed. Chromium uses `/srv/pitv/var/10ab46e6/chromium-profile`.
- Daemon listener: `127.0.0.1:28190` only. No LAN endpoint or CDP listener is enabled. The kiosk displays the PiTV local page on HDMI without an SSH tunnel.

## Observations and checks

- Debian 13 ARM64; Chromium reports installed, version `1:156.0.8078.114-1~deb13u1+rpt1`, but dependency-plan status remains `UNKNOWN` because its executable is a wrapper and supported version/provenance/runtime capabilities are not established. labwc `0.20.2-1~bpo13+1` is also `UNKNOWN` for absent version/origin policy. These binaries were used only for this owner-requested kiosk smoke test.
- The issue #90 planner ran on z-server as `pitv-dev` and reported OS `debian`/`13`/`trixie`, architecture `arm64`; Chromium and labwc remain `UNKNOWN`, while absent optional PipeWire, WirePlumber, NetworkManager and Avahi are `OPTIONAL_UNAVAILABLE`. After the QR fix, `qrencode` reports installed `4.1.1-2`/arm64 with exact ELF owner, but disposition is `UNKNOWN` because supported version range and origin policy are not yet documented.
- Pairing QR initially returned 404. `qrencode` was missing; the read-only APT simulation proposed only `qrencode` and `libqrencode4` (`4.1.1-2`, Debian Trixie arm64), with zero upgrades/removals. Downloaded package metadata showed no maintainer scripts; `libqrencode4` has an `ldconfig` trigger. The authorized targeted install completed with exactly those two packages. The endpoint now returns HTTP 200, `image/png` (715 bytes); a fixed safe fixture also generated successfully. No enrollment URL or QR payload was logged or stored.
- `/grid.html`: HTTP 200; `/settings.html`: HTTP 200; `/api/pair/qr.png`: HTTP 200 `image/png`; `/ready`: HTTP 503 because standalone Chromium is not attached to the daemon's CDP managed runtime. The kiosk was restarted with the same isolated profile after the package install.
- After the kiosk launch, MemAvailable was 613,820 KiB of 978,360 KiB; SwapFree was 1,543,328 KiB of 1,609,208 KiB. This is a shared-host sample, not a controlled benchmark or before/after comparison.
- `go test ./...`: 143 tests passed in five packages after running with permission to bind local loopback sockets. The sandboxed first attempt could not bind the `httptest` listener; no test failure was observed after allowing that local bind. `go vet ./...`, both ARM64 ELF checks, and `git diff --check` passed for the #90 worktree.
- Existing Nouride (PID 3678), Docker proxy (PID 1082), cloudflared (PID 562), and listeners on ports 18254, 18256, 8080, 20241 and 22 were observed before and after; left untouched.
- The latest observed MemAvailable with kiosk running was 449,260 KiB of 978,360 KiB; SwapFree was 1,543,328 KiB. Measurements fluctuate and are not controlled performance evidence.

## Review access and rollback

The owner reviews directly on the attached display; the SSH forwarding command above remains available for separate remote web review. Stop only after verifying each PID's owner and executable; do not use `pkill` or stop by process name. After stopping, the previous PiTV release can be restored by atomically switching `/srv/pitv/current` back to the existing `/srv/pitv/previous` target. Neither stop nor rollback has been exercised; the review kiosk is being kept available.

## Not verified

Actual provider route/playback, daemon-managed browser lifecycle, `/ready` success, phone pairing/control, TLS onboarding, QR scan with a phone, stop/reap, rollback, repeated deployment, physical audio, controlled workload, playback, latency, and dedicated/clean-image installation remain open. HDMI connector, kiosk process and PNG endpoint are confirmed but the display image was not captured independently. Chromium emitted D-Bus/Vulkan warnings and labwc lacked optional Xwayland; no compatibility/performance conclusion follows. Do not close #3, #56, #90, or any release gate from this evidence.

## Follow-up after PR #93 — 2026-12-01

- Main is now `06ba4597f6fbb7a6369869e05e81bdd3634bf7a7`. `/srv/pitv/current` selects `/srv/pitv/releases/06ba4597`; `/srv/pitv/previous` selects the former active `/srv/pitv/releases/10ab46e6`. The daemon binary and isolated profile were retained; only the versioned web asset changed.
- PR #93 replaced the QR error fallback that exposed the enrollment URL with a non-secret service message, and removed the unnecessary URL query string from the QR image request. Two GitHub Actions jobs passed. Local `go build -o /private/tmp/pitv-daemon-qr ./daemon` and `git diff --check` passed.
- The versioned `/grid.html` returned HTTP 200 and contained the new error state. On restart, the daemon initially retained its recorded host-LAN TLS bind; after checking #90's no-LAN-before-trust requirement, I rebound only the PiTV HTTPS listener to loopback. The final `/proc/net/tcp` check showed both PiTV HTTP and TLS listeners on `127.0.0.1`; the existing certificate, key, device state and config paths were preserved. Phone TLS trust/onboarding remains unverified, so remote control is not claimed.
- Pairing was inactive with enrolled devices present, so `/api/pair/qr.png` correctly returned 404 during the latest check. The previous active-session check returned a PNG after installing `qrencode`; no current QR token was opened or displayed for this refresh, and no phone scan was attempted.
- The latest DRM check reported `HDMI-A-1` disconnected, with no `labwc` or Chromium kiosk process present. The kiosk cannot currently be visually reviewed until the display is reconnected. The daemon remains on its loopback Home route; the earlier isolated Chromium profile remains untouched. No unrelated host service was changed.
- Latest observed `MemAvailable` was 770,412 KiB of 978,360 KiB and `SwapFree` was 1,568,392 KiB. This is an uncontrolled shared-host sample, not a benchmark.

## Latest refresh — 2026-12-01

- Fetched `origin/main`; local checkout is clean at `87db970` (PR #98). `/srv/pitv/current` resolves to `/srv/pitv/releases/06ba4597`.
- A read-only SSH check found the loopback daemon serving `/grid.html` with HTTP 200. Both `HDMI-A-1` and `HDMI-A-2` report `disconnected`; no PiTV Chromium or labwc process is running. Direct kiosk display review remains blocked until a display is reconnected.
- `/api/pair/qr.png` returned 404. The latest recorded state has pairing closed, for which this response is expected. The pairing-state JSON could not be safely filtered on-host because `jq` is absent; no response containing a pairing URL or secret was printed.
- `/usr/bin/qrencode` reports version 4.1.1. It generated a PNG from the non-secret fixture `https://pitv.invalid/#fixture`; the resulting file's first eight bytes were the PNG signature `89 50 4e 47 0d 0a 1a 0a`. This verifies the installed encoder can produce PNG output, not an active enrollment QR or a physical scan.
- No host or PiTV process state was changed during this refresh. No screenshot, phone scan, or visual QR verification was possible.

## HDMI reconnected — 2026-12-01

- The owner reported the display connected. A DRM status check showed HDMI-A-1 `connected` and HDMI-A-2 `disconnected`. No existing compositor or Chromium process was observed before launch.
- Started the existing isolated `pitv-dev` labwc session and Chromium kiosk using the saved profile and temporary video/render groups. The daemon on loopback port 28190 and `/srv/pitv/current` release `06ba4597` were preserved. The compositor and browser processes and Wayland socket were observed; `/grid.html` returned HTTP 200.
- Pairing remained closed and `/api/pair/qr.png` returned 404. No enrollment token was opened, no screen capture or phone scan was performed, and the remote TLS listener remained loopback-only. Process presence and HDMI connection do not prove the image is visible or the QR is scannable. The kiosk remains running for owner review.
