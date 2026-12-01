# PiTV daemon API

The daemon serves an HTTP + WebSocket API. Two listeners:

- **`:8090` (loopback)** — plain HTTP, what the TV's Chromium uses.
- **`:8443` (LAN, TLS)** — HTTPS/WSS, what the **phone** uses (a browser needs a
  secure context for WebCrypto).

Sensitive endpoints are **loopback-gated in code** (they return `403` off-loopback)
regardless of which listener you hit. The tables below mark each one.

---

## HTTP endpoints

### Launch & readiness

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `/api/status` | loopback | Returns the versioned appliance-state snapshot from #57. Until domain adapters publish observations, domains remain `unknown` and overall readiness remains `awaiting_hardware`; this route is read-only and is not a hardware health claim. |
| `POST` | `/api/launch?app=<id>` | loopback | Launch a catalog app on the TV using the same server-side policy as remote `LAUNCH`. `204` on success, `404` for unknown/unconfigured apps, `503` when the provider runtime is unavailable, or `502` when launch dispatch is unconfirmed. URLs and launch policy stay server-side. |
| `GET` | `/ready` | any | `200` when Chromium/CDP is attached, `503` otherwise. |

### Jellyfin / config

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `/api/config` | any | Returns `{"jellyfinUrl": "..."}` (empty if unset). |
| `POST` | `/api/config` | any | Body `{"jellyfinUrl":"..."}`. Normalizes (adds scheme + `:8096`, strips path) and persists. Returns the stored value. |
| `GET` | `/api/jellyfin/test?url=<u>` | any | Server-side probe of `<u>/System/Info/Public` (avoids browser CORS). `{"ok":true,"name","version"}` or `{"ok":false,"error"}`. |
| `GET` | `/api/jellyfin/discover` | any | Scans the local `/24` for servers on `:8096`. `{"servers":[{"name","url"}]}`. |

### Pairing

| Method | Path | Access | Purpose |
|---|---|---|---|
| `POST` | `/api/pair/new` | loopback | Mint a one-use enrollment token. `{"enrollId","enrollSecret","ttlSeconds"}`. |
| `GET` | `/api/pair/active` | loopback | Is pairing open? `{"active":bool,"deviceCount":n,"ttlSeconds":n,"pairUrl"?}`. Opens automatically on first run before any device record exists. A paired phone can open an add-a-device window. Revoking the last device requires the local console for new enrollment. |
| `GET` | `/api/pair/qr.png` | loopback | PNG QR of the current pair URL (via system `qrencode`). `404` when pairing is closed or `qrencode` is missing; the TV shows a non-secret recovery message instead of rendering the enrollment URL as text. |
| `POST` | `/api/enroll/challenge` | LAN (rate-limited) | Body `{"enrollId"}` → `{"nonce"}` (one-use). |
| `POST` | `/api/enroll` | LAN (rate-limited) | Body `{"enrollId","nonce","deviceName","publicKey","proof"}` → `{"deviceId"}`. `proof` = `HMAC-SHA256(enrollSecret, "enroll|"+nonce+"|"+publicKey+"|"+deviceName)`. |

### Devices

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `/api/devices` | loopback | List paired devices: `[{"id","name","createdAt","lastSeen","revoked"}]`. |
| `POST` | `/api/devices/revoke` | loopback | Body `{"deviceId"}` → `{"ok":bool}`. Drops live sessions immediately. Success confirms the revocation was persisted. |

An unavailable paired-device store returns HTTP 503 with `{"error":"auth_store_unavailable"}` and blocks remote control and pairing. An interrupted write marker (`<state-file>.pending`) requires local recovery. Stop PiTV before reconciling the store against a trusted backup and the operator's last enrollment or revocation decision. Restore only a verified device list and resolve the incident before removing the marker and restarting. Preserve the failed files for local diagnosis. If the storage failure prevented creating the marker, restart can only see the last readable on-disk state. Verify the intended revocation during recovery before re-enabling remote access.

> `/debug/{kill,hang,leave,status}` exist only when the daemon is run with `-debug`
> (test fault-injection). They are absent in production.

---

## WebSocket control channel — `/ws`

The phone opens `wss://<pi>:8443/ws`. All control is authenticated per-connection and
every command is individually signed. Keys are ECDSA **P-256**; signatures are the raw
`r||s` (64 bytes) encoded base64url.

### Handshake

```
server → { "type":"challenge", "sid":"…", "challenge":"…" }     (32-byte random)
client → { "type":"auth", "device":"<deviceId>",
           "sig": base64url( ECDSA(privKey, "auth|"+sid+"|"+challenge) ) }
server → { "type":"authok", "name":"<device name>" }
```

Auth must complete within 10 s. Failure closes the socket with an `error`.

### Commands

```
client → { "type":"cmd", "seq":<n>, "action":"<ACTION>", "text":"<payload>",
           "sig": base64url( ECDSA(privKey, "cmd|"+sid+"|"+seq+"|"+action+"|"+text) ) }
```

`seq` is a strictly increasing integer per session (replay protection — a `seq` ≤ the
last accepted one is dropped). `text` is empty for most actions.

### Actions

| Action | `text` | Effect |
|---|---|---|
| `UP` `DOWN` `LEFT` `RIGHT` | — | Arrow key → spatial-nav focus move. |
| `SELECT` | — | Enter/OK → activate the focused element. |
| `BACK` | — | Browser back. |
| `HOME` | — | Return to the launcher (the Home invariant). |
| `TEXT` | the string | Type text into the focused field (≤256 chars). |
| `POINTER` | `"dx,dy"` | Trackpad: move the virtual cursor by a delta. |
| `SCROLL` | `"dx,dy"` | Trackpad: wheel scroll by a delta. |
| `CLICK` | — | Trackpad: click at the cursor. |
| `LAUNCH` | app id | Launch an allow-listed app (id resolved server-side; no URLs cross the wire). |
| `PAIR` | — | Open an "add a device" pairing window and surface the QR on the TV. **Requires an authenticated (already-paired) connection** — this is how a locked box safely admits a new device. |

### Server pushes

| Message | Meaning |
|---|---|
| `{"type":"ping"}` | Heartbeat; reply `{"type":"pong"}` (or any frame resets the deadline). |
| `{"type":"state","focus":"…"}` | Focus category for the status line. `none`, `control`, `unavailable`, `recovering`, `contenteditable`, `textarea`, or an allowlisted text input type. The frame carries no field contents or element identifiers. |
| `{"type":"input","value":"dpad"｜"trackpad"}` | The active app's preferred remote mode — the phone auto-switches. |
| `{"type":"error","code":"…"}` | `auth_failed`, `rate_limited`, `action_rejected`, etc. |

### Reference client

`web/phone.html` is the canonical browser client (WebCrypto). `scripts/verify.js`
and the `scripts/phonesim.py`-style helpers are non-browser reference clients useful
for testing the protocol over plain HTTP.

See [SECURITY.md](../SECURITY.md) for the full threat model and why the transport is
shaped this way.
