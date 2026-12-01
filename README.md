# PiTV

> **Fork development status:** PiTV's next release targets Raspberry Pi 4B 1GB, with a secure, low-latency web MVP before native mobile Wi-Fi and BLE. The following upstream description is historical baseline, not proof of qualification on the 1GB target.
>
> Roadmap v3 targets a browser-independent default TV launcher with on-demand compatible web providers and qualified native media. See [hybrid runtime contract](docs/ARCHITECTURE/RUNTIME_ROUTING.md) and [execution checkpoint](docs/EXECUTION_STATE.md). This is target scope, not implemented/qualified functionality.
>
> Start with the [PRD](docs/PRD.md), [target system design](docs/SYSTEM_DESIGN.md), [audit and validation plan](docs/AUDIT_AND_VALIDATION.md), [execution plan and linked tickets](docs/EXECUTION_PLAN.md), [requirement traceability](docs/TRACEABILITY.md), [benchmark protocol](docs/PERFORMANCE/BENCHMARK_PROTOCOL.md), and [roadmap #2](https://github.com/zckyachmd/pitv/issues/2). See [engineering instructions](AGENTS.md) before implementation.

**A phone-controlled TV appliance for the Raspberry Pi.** Flash it, plug it into
your TV, and drive a real 10-foot launcher with your phone as the remote — an
open, self-hosted alternative to Google TV / Fire TV, with no accounts, no cloud,
and no telemetry.

PiTV boots straight into a fullscreen kiosk. Your phone pairs by scanning a QR on
the screen and becomes a D-pad + trackpad remote. Your own **Jellyfin** server and
**YouTube** play with hardware video decode; other streaming sites run in the same
browser tier.

![PiTV launcher](docs/images/launcher.png)

---

## Why PiTV

- **Your media, first-class.** Point it at your own Jellyfin server (with LAN
  auto-discovery) and it plays on the TV with hardware H.264 — zero dropped frames
  on a Pi 4. YouTube runs its real 10-foot "TV" interface, also hardware-decoded.
- **Your phone is the remote.** No IR blaster, no extra hardware. Pair by camera,
  then use a D-pad for TV apps or a trackpad for mouse-driven ones — the remote
  **auto-switches** per app.
- **Private by construction.** No account, no cloud service, no phone-home. The
  browser's DevTools control channel is bound to loopback; only your paired phone
  can drive the TV, authenticated with per-device keys.
- **Honest about limits.** DRM services (Netflix, Prime) work but are capped at SD
  — a Widevine licensing wall on generic Linux hardware, not a bug we can fix. PiTV
  says so up front (see the tiers below) instead of pretending.
- **Self-contained & hackable.** The daemon is a single Go binary; the UI is plain
  vanilla HTML/CSS/JS with no build step and no external assets. Add an app in a few
  lines. See [docs/CUSTOMIZING.md](docs/CUSTOMIZING.md).

## App tiers (what actually works, honestly)

| Tier | Apps | Experience |
|---|---|---|
| **First-class** | Jellyfin, YouTube | Hardware H.264 decode, D-pad-native, full HD. This is what the box is *for*. |
| **Good** | Spotify | Audio (no video-resolution wall); mouse-driven UI → trackpad remote. |
| **Best-effort (SD)** | Netflix, Prime Video | Play, but capped ~480–540p by **Widevine L3** (see below). Trackpad remote. |
| **Blocked** | Max, Peacock | Effectively unusable on Linux browsers today. Not shipped by default. |

**Why the DRM cap?** HD/4K on Netflix et al. requires Widevine **L1**, which needs a
manufacturer-provisioned secure keybox baked into certified hardware (Roku, Fire TV,
smart TVs). A generic Pi + Chromium only has software **L3**, which every service
caps to SD. No user-agent trick or flag changes this — it's the same reason desktop
Linux Netflix is SD. PiTV's real strength is the non-DRM tier.

## Screenshots

| Setup wizard | Phone remote | Pairing |
|---|---|---|
| ![Settings](docs/images/settings.png) | ![Remote](docs/images/remote.png) | ![Pairing](docs/images/pairing.png) |

---

## Hardware

- **Raspberry Pi 4** (2 GB or more), the target and proven platform. The Pi 4's
  V4L2 decoder does H.264 ≤1080p and HEVC in hardware (no VP9/AV1 — PiTV forces
  H.264 where it can). A Pi 5 will also work.
- microSD card, a power supply that won't brown out (under-voltage causes flaky
  decode), and an HDMI TV.
- Wi-Fi or Ethernet. Wi-Fi is expected to be configured at flash time (below);
  SoftAP onboarding for headless Wi-Fi setup is a planned future slice.
- A phone (iOS or Android) with a camera, on the same network.

## Quick start

**1. Flash Raspberry Pi OS (64-bit, with-desktop or Lite) with Raspberry Pi Imager.**
In the Imager **gear menu** set your Wi-Fi, hostname `pitv`, and enable SSH. (Your
Wi-Fi password stays on your machine — it never enters this repo.)

**2. Install PiTV.** SSH in and run the installer — it turns stock Raspberry Pi OS
into the kiosk (labwc + Chromium + the daemon, autologin, quiet boot):

```bash
git clone <this-repo> pitv && cd pitv
sudo bash scripts/install.sh
sudo reboot
```

**3. Pair your phone.** On first boot — with no phone paired yet — the TV shows a
**"Pair your phone"** QR automatically. Do not accept or bypass a browser
certificate warning. The prototype still uses a self-signed development
certificate; the trusted private-CA and owner-certificate onboarding in
[ADR 0001](docs/ADR/0001-local-tls-trust.md) is not implemented or qualified yet.
Do not use this prototype flow with real credentials until that work is complete.

**4. Point it at your media.** Open **Settings** on the launcher → it scans your LAN
for Jellyfin, or type your server address. Save, and the Jellyfin tile opens your
library on the TV.

That's it. The box boots to the launcher, survives crashes and reboots, and your
phone reconnects automatically.

---

## How it works (in one diagram)

```
   phone (browser)              Raspberry Pi                         your TV
  ┌───────────────┐    WSS     ┌──────────────────────┐   CDP      ┌──────────┐
  │ D-pad /       │──/ws──────▶│ pitv-daemon (Go)     │──loopback─▶│ Chromium │
  │ trackpad /    │◀──────────▶│  · phone auth (ECDSA)│  :9222     │  kiosk   │──▶ HDMI
  │ QR pairing    │  :8443 TLS │  · input translator  │            │ (labwc)  │
  └───────────────┘            │  · Chromium watchdog │            └──────────┘
                               │  · pairing / config  │
                               └──────────────────────┘
```

The phone speaks only to the daemon. The daemon translates semantic actions
(`UP`/`SELECT`/`POINTER`…) into Chrome DevTools Protocol input events and injects a
spatial-navigation script so even TV-hostile web pages become D-pad-navigable. It
also owns the Chromium process — health-checking it and recovering from crashes or
hangs without rebooting the Pi.

Full detail: **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**.

## Documentation

| Doc | What's in it |
|---|---|
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Components, boot chain, the phone protocol, app tiers, input profiles, recovery. |
| [docs/CUSTOMIZING.md](docs/CUSTOMIZING.md) | Add/remove an app, restyle the UI, the D-pad spatial-nav contract, config fields, the deploy loop. |
| [docs/API.md](docs/API.md) | Daemon HTTP + WebSocket reference (launch, config, jellyfin, pairing, devices). |
| [SECURITY.md](SECURITY.md) | Threat model, pairing protocol, credential format, transport decision. |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Dev setup, building, the verify test suites, the screenshot loop, conventions. |
| [PI_VALIDATION.md](PI_VALIDATION.md) | On-hardware validation runbook (decode, thermal, RAM, recovery). |

## Project layout

| Path | Role |
|---|---|
| `daemon/main.go` | HTTP + phone-WebSocket server, CDP client (loopback), input translator, pairing/config routes, TLS. |
| `daemon/supervisor.go` | Chromium lifecycle owner: launch, health-check, recover (crash/hang/off-launcher), the Home invariant, per-app input profiles. |
| `daemon/auth.go` | Device pairing, ECDSA challenge-response, per-message signing, rate limiting, revocation, the pairing-window state machine. |
| `daemon/config.go` | Appliance config store (Jellyfin URL) + LAN discovery helpers. |
| `daemon/tlscert.go` | Prototype self-signed certificate; not trusted product onboarding. |
| `web/grid.html` | The launcher — SLATE 10-foot UI, app tiles, first-run pairing overlay, Jellyfin nudge. |
| `web/settings.html` | Jellyfin setup wizard (LAN discovery, test, save). |
| `web/phone.html` | The phone remote (D-pad, trackpad, mode toggle, pairing, add-a-device). |
| `web/spatialnav.js` | Injected per-page spatial navigation (D-pad → native focus) + trackpad cursor. |
| `web/h264ify.js` | Injected codec filter that forces H.264 where the Pi has no hardware VP9/AV1. |
| `scripts/install.sh` | Turns stock Raspberry Pi OS into the kiosk appliance (idempotent). |
| `scripts/verify*.sh` | Headless automated proofs: input injection, crash recovery, security. |
| `systemd/pitv.service` | Optional systemd supervision unit (systemd → daemon → Chromium). |

## Status

Running and validated on real Pi 4 hardware: boots clean, hardware-decodes
Jellyfin/YouTube with zero dropped frames, survives reboots and crash recovery,
phone pairing + control proven end-to-end. Open next steps: a native player tier
(Kodi) for local HEVC, SoftAP Wi-Fi onboarding, and a pre-baked pi-gen image.

## Origin

PiTV began as a single hard question — *can a phone drive an arbitrary web page on a
TV, over the network, through the browser, using D-pad actions, and type into login
fields?* — proven headlessly before any distro was built. That proof grew into the
appliance. The automated proofs still live in `scripts/verify*.sh` and still pass.

## License

[MIT](LICENSE). Use it, fork it, ship it.
