# Platform compatibility matrix

Issue [#56](https://github.com/zckyachmd/pitv/issues/56). This is the current
compatibility target and inventory, not a claim that a clean install passed.
Package versions not observed on a clean image remain unknown.

## Profiles

| Profile | Evidence | Status |
|---|---|---|
| PiTV target | Raspberry Pi 4B, 1GB, ARM64; Raspberry Pi OS Lite 64-bit, Debian 13 Trixie | Candidate target; clean-image install and runtime qualification not run |
| Existing `z-server` | Pi 4B Rev 1.1; Debian 13.8 Trixie, `ID=debian`, ARM64; kernel `6.18.60+rpt-rpi-v8`; root ext4 | Shared-host inventory and loopback PiTV daemon at `/srv/pitv`; a direct HDMI kiosk ran earlier, but the latest HDMI-A-1 state is disconnected and no compositor/browser is active. Not a clean-image/system installer fixture; retain unrelated services. |

The official Raspberry Pi OS downloads page lists the 64-bit Lite image dated
2026-11-30, based on Debian 13 Trixie with kernel 6.18, compatible with Pi 4B.
Its image SHA256 is
`a1237f5d966949f753d3aa645f3470beeabe7a392e647e6479b50aae33ed809d`; the listed
storage requirement is 2,960 MB. This hash identifies that published image and
must be refreshed from the official page before preparing a test card.

## Runtime and package matrix

| Component | Classification | Recorded version / state |
|---|---|---|
| Linux userspace | Required | ARM64, Debian 13 Trixie base; target image qualification pending |
| Kernel / KMS | Required for TV display | Official image metadata says kernel 6.18; shared host runs `6.18.60+rpt-rpi-v8`; active KMS mode and connector behavior unknown |
| systemd | Required | Shared host `257.13-1~deb13u1`; target image version unknown |
| Default Home/settings/pairing/recovery | Required, browser-independent | Toolkit and package selection pending #53/#75/#22; no package/version pinned |
| Chromium | Optional provider runtime, on demand | Shared host package `1:156.0.8078.114-1~deb13u1+rpt1`, ARM64. A prior manual kiosk used a dedicated profile under `pitv-dev`; executable is package-owned, but supported provenance/version policy and provider/runtime capabilities remain `UNKNOWN`. No kiosk process is active in the latest check. |
| `qrencode` / `libqrencode4` | Required for on-screen pairing QR | Installed after an APT simulation proposed only these two Debian Trixie ARM64 packages; version `4.1.1-2`. The endpoint returned a PNG when pairing was active. Pairing is currently closed, so `/api/pair/qr.png` correctly returns 404. Broader origin/version policy remains unqualified. |
| labwc / Wayland | Optional pending launcher selection | Shared host package `0.20.2-1~bpo13+1`, ARM64; no compositor is active in the latest check. Supported provenance/version policy and display capability remain `UNKNOWN`. |
| PipeWire / WirePlumber | Optional pending audio design | Not installed on shared host; target versions and actual audio capability unknown |
| NetworkManager | Host-profile dependent | Not installed on shared host; shared networking must not be replaced |
| Native media player | Optional only after #77 evidence | Not installed/qualified; supported codecs and decoder path unknown |
| Servo / WPE WebKit | Research candidates only | Not installed; no support or performance claim |
| Storage | Required | Shared host root is ext4; device type, clean image free-space requirement after PiTV install, and write endurance unknown |

The earlier `z-server` package inventory found `raspi-firmware 1:1.20260915-1`,
`linux-image-rpi-v8 1:6.18.60-1+rpt1`, and `systemd 257.13-1~deb13u1`; it recorded
PipeWire, WirePlumber, NetworkManager, and the queried Wayland/media packages
as absent. A later pre-install read-only check on 2026-12-01 found
`/usr/bin/chromium` and an existing Chromium process. It was not reused; PiTV
uses its own profile. The authorized kiosk review later observed Chromium
`1:156.0.8078.114-1~deb13u1+rpt1` and labwc `0.20.2-1~bpo13+1`, both ARM64.
On 2026-12-01, the ARM64 PiTV daemon and web assets from main
`8f0ce553c70661c540e3b9f28fccf885053c5a1c`
were first staged under `/srv/pitv/releases/8f0ce553`. The current review release
is `06ba4597`; `/srv/pitv/current` selects it and `/srv/pitv/previous` retains
`10ab46e6`. Its dedicated non-root `pitv-dev` daemon serves the Home route on
loopback. Both the HTTP and TLS listeners now bind only to loopback until the
TLS trust contract is qualified. The previous kiosk used its isolated profile
and temporary process-only device groups; the latest HDMI-A-1 check is
disconnected, and no Chromium/labwc process is active. The QR endpoint returned
`image/png` after the scoped two-package simulation/install, but currently
returns 404 because pairing is closed. No host firewall, boot, hostname,
display-manager, or unrelated service settings changed. This does not qualify
the target image or production installer.

## Compatibility and upgrades

- The install preflight accepts only ARM64 with a Debian 13 Trixie userspace.
  That identifies the compatible OS base; it does not prove Raspberry Pi
  hardware, image provenance, display, audio, network, or runtime support.
- 32-bit ARM, x86, other Debian releases, and other distributions are currently
  unsupported by the installer. Other OS/runtime combinations remain unknown,
  not implicitly compatible.
- Package point updates require regression checks on the supported image before
  release. Do not pin unobserved package versions or use `rpi-update` as a normal
  upgrade path.
- For a major Raspberry Pi OS change, prepare a new image and test migration;
  do not perform an in-place major-version upgrade. Keep the previous image
  available for rollback.
- The existing installer still provisions its current labwc/Chromium/network
  stack. Hybrid package selection must be reconciled in #34 after #53/#75/#76/#22
  choose the launcher/runtime; this table does not qualify that installer flow.

## Reproducible qualification plan

1. Use a spare/disposable Pi 4B 1GB and storage device. Verify the current
   official Lite image checksum before writing; do not reuse the shared host as
   the test fixture.
2. Record the image release, hash, `os-release`, kernel, firmware and complete
   relevant package versions before installation. Record display mode, audio
   endpoint, storage, temperature, power and network.
3. Build the daemon on the development host, verify its ARM64 ELF, and run the
   installer only on that disposable image. Capture preflight output and package
   changes. Exercise default Home, provider start/stop, browser profile
   preservation, recovery, display, audio and network against the selected
   runtime contract.
4. Test an in-place package update within the same Trixie release and a clean
   image replacement/migration from the prior supported image. Verify rollback
   by booting the retained prior image. Record each expected/actual result and
   whether the evidence is simulated or physical.

No clean-image installation, package upgrade, or runtime qualification was run
for this matrix. Those physical acceptance items remain open under #56/#34/#44.

## Existing dependency reuse — early shared-host development (#90)
The owner requests parallel runtime installation/testing on z-server while MVP implementation continues. Chromium and labwc are used only for the isolated kiosk; their compatibility remains unknown pending supported package policy and capability evidence. The QR fix installed only `qrencode` and `libqrencode4` after simulation. Missing required packages need a read-only APT plan; incompatible/unknown packages need an actionable decision, while optional unavailable packages do not block core. Occupied ports, browser profiles and display seats are independent resource checks. See [shared-host development](OPERATIONS/SHARED_HOST_DEVELOPMENT.md). No production/clean-image acceptance claimed.
