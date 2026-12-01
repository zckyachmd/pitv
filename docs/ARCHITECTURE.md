# PiTV architecture

How the pieces fit together, why they're shaped the way they are, and where to look
when you want to change something.

## The 10,000-foot view

PiTV is **one Go daemon** driving **one Chromium kiosk** on the TV, controlled by a
**phone browser** over a WebSocket.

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

Three deliberate boundaries:

1. **Chrome DevTools Protocol (CDP) is loopback-only** (`127.0.0.1:9222`). The LAN
   never touches CDP. The phone talks to the daemon; the daemon talks to Chromium.
2. **The phone sends *semantic actions*, never keys or URLs.** `UP`, `SELECT`,
   `POINTER`, `LAUNCH <app-id>` — a closed enum. The daemon resolves them to CDP
   input and to server-side URLs. A hostile controller can't inject a shell or an
   arbitrary address.
3. **The web UI is dumb and self-contained.** No build step, no framework, no
   network fetches for assets. The daemon *injects* the navigation behavior into
   every page at load, so even a page with no key handlers becomes D-pad-drivable.

## Boot chain

On the Pi, the kiosk user `pitv` autologins on tty1 and starts the compositor, which
launches everything else:

```
getty autologin (pitv) → ~/.bash_profile
  → labwc -s ~/.config/labwc/pitv-start.sh
      → (while true) pitv-daemon -launch-chrome …   # supervised loop
          → Chromium --kiosk http://127.0.0.1:8090/grid.html
```

`pitv-start.sh` runs the daemon in a `while` loop so a daemon exit relaunches it;
the daemon in turn owns and relaunches Chromium. That's **two layers of
supervision** — see *Recovery* below. (`systemd/pitv.service` is an alternative that
puts systemd in the outer role; the shipped install uses the labwc loop.)

State lives in `/var/lib/pitv/` (mode 0700, owned by `pitv`): `devices.json`
(paired public keys), `config.json` (Jellyfin URL), `cert.pem`/`key.pem`
(self-signed TLS), `chrome/` (the browser profile — cookies, Widevine), and
`daemon.log`.

## Ports

| Port | Bind | Purpose |
|---|---|---|
| `8090` | loopback | Plain HTTP. What Chromium loads (`/grid.html`) — no cert prompt on loopback. All `/api/*` and `/ws` are served here too, but the sensitive ones are loopback-gated in code. |
| `8443` | LAN | HTTPS/WSS for the **phone**. A browser only exposes WebCrypto in a secure context, so the phone *must* use TLS (see [SECURITY.md](../SECURITY.md) §4). |
| `9222` | loopback | Chromium CDP. Never exposed to the LAN. |

## The daemon

One binary, a few files, each with a clear job:

### `supervisor.go` — Chromium lifecycle & input
Owns the browser process and the CDP session. Responsibilities:

- **Launch & recover.** Starts Chromium in its own process group; a watchdog
  (`healthLoop`) pings the renderer over CDP every 1.5 s. Two consecutive failed
  pings ⇒ a hang ⇒ kill + relaunch + reattach, all without rebooting. Process death
  is caught the same way.
- **The Home invariant.** `home()` always navigates back to the launcher and, if CDP
  won't answer, escalates to a full recovery (which also lands on Home).
- **Input dispatch.** Translates actions into `Input.dispatchKeyEvent` (D-pad/OK) and
  `Input.dispatchMouseEvent` (trackpad move/click/scroll). It keeps a **virtual
  cursor** (position, viewport) for trackpad mode.
- **Per-app launch.** `launchApp(id)` applies the app's UA override + H.264 filter,
  navigates, and **pushes the app's input profile** to connected phones (below).
- **Phone registry.** Tracks connected controllers so it can broadcast input-profile
  changes and (for pairing) surface the launcher.

### `main.go` — server, protocol, translation
The HTTP/WS server, the CDP client, and the semantic-action layer.

- Serves the web UI and the `/api/*` routes (see [API.md](API.md)).
- `serveWS` runs the phone control channel: challenge/response auth, then a loop that
  verifies each signed command and calls `execAction`.
- `controlActions` is the closed action enum. Both `/api/launch` and phone
  `LAUNCH` pass the app id to `Supervisor.launchApp`, which resolves `appCatalog`
  and applies its URL, UA, codec, and input policy. URLs never cross the phone
  protocol.

### `auth.go` — pairing & control auth
Device pairing (QR → HMAC-proven enrollment), ECDSA challenge-response on connect,
per-message signing with a monotonic sequence (replay protection), rate limiting,
revocation, and the **pairing-window state machine** (below). Persists **only public
keys** — no secret material at rest.

### `config.go` — appliance config
A thread-safe JSON store (`config.json`) for the Jellyfin URL, plus LAN helpers:
`localIPv4()` (for the pairing URL) and a `/24` Jellyfin discovery scan.

### `tlscert.go` — prototype TLS certificate
The current prototype generates a self-signed certificate. It is not the trusted
v0.1 onboarding flow: do not bypass browser warnings or use it for real pairing.
Issue #13 implements the accepted local-CA and owner-certificate lifecycle from
[ADR 0001](ADR/0001-local-tls-trust.md).

## The web surfaces

Three pages, one design language ("SLATE"), all vanilla and self-contained:

- **`grid.html`** — the launcher. A row of app tiles, a clock/status bar, the
  first-run pairing overlay, and the Jellyfin first-run nudge.
- **`settings.html`** — the Jellyfin setup wizard (discover / test / save).
- **`phone.html`** — the remote (D-pad, trackpad, mode toggle, pairing, add-a-device).
  `index.html` is a byte-for-byte copy of it, so `https://<pi>:8443/` lands on the
  remote.

Two scripts are **injected by the daemon** (via CDP `addScriptToEvaluateOnNewDocument`)
into *every* page, including third-party sites:

- **`spatialnav.js`** — geometric spatial navigation. On each arrow key it moves
  native focus to the nearest focusable element in that direction; on OK/Enter it
  synthesizes a `click()` on non-native focusables. It also draws the trackpad
  cursor sprite. It *yields* to pages that ship their own 10-foot key handling
  (e.g. `youtube.com/tv`).
- **`h264ify.js`** — hides VP9/AV1 from the page's codec queries so services serve
  H.264, which the Pi decodes in hardware. Injected only for apps flagged `H264`.

## The phone control protocol (summary)

Full spec in [API.md](API.md) and [SECURITY.md](../SECURITY.md). In short:

1. Phone opens `wss://<pi>:8443/ws`. Daemon sends a `challenge`.
2. Phone signs it with its device key → `authok`.
3. Every command is `{type:"cmd", seq, action, text, sig}` where `sig` is an ECDSA
   signature over `cmd|sid|seq|action|text`. `seq` must increase (replay guard).
4. The daemon pushes `{type:"input", value:"dpad"|"trackpad"}` when an app launches,
   so the remote auto-switches modes.

## App tiers & the catalog

Each entry in `appCatalog` (in `main.go`) declares how an app launches:

```go
type appEntry struct {
    URL   string // where to navigate
    UA    string // optional user-agent override (e.g. request a TV UI)
    H264  bool   // inject the codec filter (Pi has no HW VP9/AV1)
    Input string // "dpad" (default) | "trackpad" — the phone auto-switches
}
```

- **YouTube** uses a PlayStation user-agent to get the D-pad-native `youtube.com/tv`
  leanback UI, plus `H264:true` so the hardware decoder engages.
- **Jellyfin** fills its URL at launch from `config.json`; `H264:true`.
- **Netflix/Prime** get the default UA, no codec filter (encrypted streams negotiate
  their own), and `Input:"trackpad"` because their UIs are mouse-driven.

Adding an app is a catalog entry + a grid tile — see [CUSTOMIZING.md](CUSTOMIZING.md).

## Per-app input profiles

TV-native apps want a D-pad; DRM/desktop apps want a pointer. Rather than make the
user toggle, the daemon pushes the app's `Input` profile to every connected phone on
launch (and `dpad` on Home). The phone's WebSocket handler flips the remote UI
automatically; a manual toggle still overrides.

## Recovery & the Home invariant

The appliance must never get stuck. The daemon detects three failure modes and heals
without a reboot:

| Failure | Detection | Response |
|---|---|---|
| Chromium process death | process waiter | relaunch + reattach → launcher |
| Renderer hang (process alive, main thread wedged) | CDP ping times out twice | kill + relaunch → launcher |
| An app navigated away / crashed to `about:blank` | Home button / watchdog | `home()` forces a return, escalating to recovery if needed |

The persistent `--user-data-dir` is reused across relaunches (cookies + Widevine
licenses survive a crash); stale singleton locks are cleared automatically.

## Key Chromium flags (and two hard-won gotchas)

- `--password-store=basic` — **essential.** The `pitv` user autologins with no
  password, so the GNOME keyring is never unlocked; without this flag Chromium blocks
  on a modal "unlock keyring" dialog and the screen stays white.
- **Do *not* add `--use-gl=egl`.** It conflicts with the Raspberry Pi Chromium mods'
  `--use-angle=gles`, wedging the GPU process into a crash loop and disabling
  hardware video decode. Leaving it off lets the Pi's V3D decoder engage.

These are documented inline in `supervisor.go` and `install.sh` because both cost
real debugging time.

## Where to go next

- Change how it looks or add an app → [CUSTOMIZING.md](CUSTOMIZING.md)
- Talk to the daemon / integrate → [API.md](API.md)
- Understand the security posture → [SECURITY.md](../SECURITY.md)
- Build, test, and deploy changes → [CONTRIBUTING.md](../CONTRIBUTING.md)

## Browser recovery behavior (#7)

Browser process liveness and launcher readiness are checked separately. A live Chromium without a usable CDP connection first gets a bounded reattach attempt. If reattach fails, the managed supervisor can restart its own Chromium. It publishes readiness only after navigation to Home, the navigation script and a responsive renderer are confirmed. On repeated failures it backs off, enters a cooldown and logs the next action for the operator. A Home request or watchdog observation cannot start a second recovery. Shutdown cancels reconnect and joins cleanup of the managed Chromium. External Chromium processes are not owned or killed by PiTV.

The existing readiness endpoint reports unavailable while recovery is pending. Loopback fault fixtures and disposable headless browser tests exercise process death, lost CDP and a hung renderer. Physical Pi recovery time remains part of release acceptance.
