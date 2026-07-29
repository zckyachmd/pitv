# PiTV — Security model (pairing + control authentication)

Status: running on real Raspberry Pi 4 hardware; the control protocol is covered by
automated tests and the pairing/onboarding flow is validated end-to-end on-device.

Automated proof: `scripts/verify-security.sh` → **14/14** checks, covering pairing,
auth, revocation, replay, malformed/oversized input, origin, and action authz.

---

## 1. Threat model

**Assets:** control of the TV (input injection), the set of paired devices, and
each phone's private signing key.

**In scope / defended:**

| Threat | Defense |
|---|---|
| A LAN device controlling the TV without pairing | WS challenge-response auth required before any action; unauthed sockets are closed. |
| Replaying a captured pairing token to enroll a rogue device | Enrollment token is one-use, short-lived (~90s), and proven via HMAC over a server nonce — the token never crosses the network in the clear. |
| Replaying/forging control messages | Every command is ECDSA-signed over `sid+seq`; monotonic `seq` rejects replays, wrong signatures are dropped. |
| A stolen device store | Server persists **only public keys** — no secret material at rest. |
| A revoked/lost phone still acting | Revocation drops live sessions immediately and fails re-auth. |
| Controller sending shell/arbitrary URLs | Actions are a closed enum; `LAUNCH` takes an app **id** resolved to a URL server-side. No URL/shell ever accepted. |
| Cross-site / drive-by control from another origin | `Origin` validated on WS upgrade; malformed/oversized frames close the socket. |
| Brute forcing pairing or auth | Per-IP rate limiting on enrollment and auth failures. |
| A LAN attacker making the box show a pairing QR / minting a token | The mint (`/api/pair/new`), status (`/api/pair/active`) and QR (`/api/pair/qr.png`) endpoints are **loopback-only** (`403` off-loopback). Only code on the box can create a pairing token; the enrollment secret only ever appears in the on-TV QR. |
| Reopening pairing on an already-set-up box | After the first device enrolls, pairing **locks**. It only reopens when an **already-authenticated (paired)** phone sends a signed `PAIR` command. A stranger with no paired device cannot reopen it (except with SSH/console access). |

**Explicitly OUT of scope (documented, not hidden):**

- **Confidentiality on plain HTTP/WS.** Without TLS, a passive LAN eavesdropper can
  see *which buttons you press* and search text. Auth/integrity/replay still hold
  (keys never transit), but content is visible. → addressed by the TLS decision below.
- **A fully compromised LAN with active MITM + DoS.** An on-path attacker can drop
  or delay traffic (deny service). They cannot forge or replay commands (no key),
  but they can disrupt. This is a home-LAN appliance, not a hostile-network device.
- **Physical access to an unlocked paired phone** (holds the private key in IndexedDB).
- **A compromised Pi** (root on the appliance = game over; out of scope for a remote).

---

## 2. Exact pairing protocol

The QR code is the **out-of-band secure channel**: shown on the TV, read by the
phone camera, never transmitted over the network.

```
TV/console (loopback only)                 Phone (browser)                 Daemon
--------------------------                 ---------------                 ------
POST /api/pair/new  ───────────────────────────────────────────────────▶  mint:
                                                                            enrollId (public)
                                                                            enrollSecret (32B, one-use, 90s)
  render QR: https://<host>/#pair=<enrollId>.<enrollSecret>
        │
        │  (scanned by camera — OFF NETWORK)
        ▼
                         read enrollId + enrollSecret from QR
                         generate ECDSA P-256 keypair
                            (private: non-extractable, IndexedDB)
                         POST /api/enroll/challenge {enrollId} ──────────▶  issue one-use nonce
                         ◀───────────────────────────────────────────────  {nonce}
                         proof = HMAC-SHA256(enrollSecret,
                                   "enroll|"+nonce+"|"+pubKey+"|"+name)
                         POST /api/enroll {enrollId, nonce, deviceName,
                                           publicKey, proof} ────────────▶  verify HMAC (const-time),
                                                                            expiry, one-use, pubkey valid
                         ◀───────────────────────────────────────────────  {deviceId}
                         store {deviceId, privateKey} in IndexedDB
```

The `enrollSecret` never leaves the QR→camera path; only an HMAC *proof* of it is
sent, bound to the phone's public key and chosen name (so an eavesdropper can't
swap in their own key).

### Control-channel auth (every connection)

```
Phone connects WS ─────────────────────────────────────────────▶ daemon
                  ◀── {type:"challenge", sid, challenge(32B rand)} ──
sig = ECDSA(privateKey, "auth|"+sid+"|"+challenge)
{type:"auth", device:deviceId, sig} ───────────────────────────▶ verify vs stored pubkey,
                                                                   not revoked, rate-limited
                  ◀── {type:"authok", name} ──────────────────────
```

### Per-command integrity (every message)

```
seq += 1
sig = ECDSA(privateKey, "cmd|"+sid+"|"+seq+"|"+action+"|"+text)
{type:"cmd", seq, action, text, sig} ──────────────────────────▶ seq > lastSeq (replay guard),
                                                                   verify sig, action allow-listed,
                                                                   LAUNCH id ∈ known apps
```

### First-run onboarding & the pairing window

Pairing is not permanently open — it is gated by a small state machine so an
already-configured box never sits with an open door.

**Pairing is "open" only when:**

1. **Zero devices are enrolled (first-run bootstrap).** A fresh box has no way to
   establish a first trusted remote except by showing the QR — so the TV shows it
   automatically. The root of trust here is **physical access to the HDMI output**
   (you can see the QR), exactly like pairing a Roku / Apple TV / Chromecast. A
   network-only attacker is fully blocked: they can't mint (loopback-only) and the
   secret only exists on the screen.
2. **A paired phone opened an add-a-device window.** Once ≥1 device is enrolled, the
   box **locks** and the auto-QR never reappears. To add another device, an
   already-authenticated phone sends a signed `PAIR` command, which opens a short
   window and surfaces the QR on the TV. Only a trusted device can do this.

**Self-limiting exposure:** the on-screen token is **one-use** and **~90 s**, and it
**rotates** while the window is open (a photographed code dies within the minute).
The window **closes the instant a device enrolls** (first-run locks after the first
phone; an add-a-device window is satisfied) and otherwise expires on its own.

```
deviceCount == 0            ─┐
                             ├─▶  pairing OPEN  ──▶  TV shows rotating QR  ──▶  enroll  ──▶  LOCKED
paired phone sends PAIR ────┘         (window)                                   │
   (authenticated)                                                              └─▶ window cleared
```

The status endpoint `/api/pair/active` and the QR renderer `/api/pair/qr.png` are
**loopback-only**; the QR PNG is produced by the system `qrencode`, so no
pairing-secret-bearing code ever runs in a LAN-reachable context.

---

## 3. Credential storage format

**Server** (`-state` file, default `/tmp/pitv-devices.json`, mode 0600): a JSON
array of devices. **No secrets** — public keys only:

```json
[
  {
    "id": "mAOY4e_5P3AP",
    "name": "Pixel-A",
    "pubKey": "<base64url raw P-256 point, 65 bytes>",
    "createdAt": "2026-07-28T14:42:03Z",
    "lastSeen": "2026-07-28T14:42:05Z",
    "revoked": false
  }
]
```

On "credentials stored hashed at rest": we use **asymmetric** keys, so the server
stores only *public* keys — strictly stronger than hashing a shared secret, because
the stored value cannot impersonate the device. The private key (the actual
credential) is generated **non-extractable** in the phone's WebCrypto and lives in
IndexedDB; it never reaches the server or JavaScript-readable memory.

Pending enrollment secrets and nonces live **in memory only**, are one-use, and
expire in seconds.

---

## 4. Transport-security decision

### The forcing constraint (measured, not assumed)

A phone **browser** only exposes WebCrypto (`crypto.subtle`) in a **secure context**
— HTTPS or `localhost`. Over `http://<lan-ip>` there is **no crypto API**, so the
controller cannot sign anything. This is why transport can't be hand-waved: the
auth scheme *requires* a secure context on the phone.

### Options compared

| Option | Phone trust story | Confidentiality | WebCrypto works? | Verdict |
|---|---|---|---|---|
| **HTTP/WS, trusted-LAN threat model** | none needed | ❌ eavesdroppable | ❌ not on LAN-IP | Fine for a **non-browser** client (our test harness), not for a phone browser. |
| **Self-signed HTTPS + first-use accept** | one-time "not private" warning, then trusted | ✅ | ✅ | **CHOSEN.** Smallest thing that both unlocks WebCrypto and encrypts transport, with no cloud/DNS. |
| **App-layer AE after QR pairing** | none needed | ✅ (payload) | ❌ can't run in browser over plain http | Sound in theory, blocked by the secure-context rule for a browser controller. |
| **Native controller app** | ships its own trust | ✅ | n/a (native crypto) | Best long-term UX; deferred (not a browser). |
| **Tailscale HTTPS** | real cert via `tailscale cert` | ✅ | ✅ | Great **for users already on Tailscale**; optional add-on, not a baseline. |

### Chosen for this prototype

**Self-signed HTTPS with a persisted cert (`-tls`)**, SANs covering the Pi's LAN/mDNS
addresses, accepted once by the phone. Enabled in `run-watch.sh`.

**What it protects:** device authentication, message integrity, replay protection,
**and** confidentiality of control traffic, with no cloud, no DNS ownership, no CA.

**What it does NOT protect:** it is not a CA-trusted cert, so the *first* connection
shows a browser warning the user must accept (documented, expected). It does not
defend a fully compromised LAN against denial of service. It is not a substitute for
a native app's stronger trust pinning later.

Automated tests run over **plain HTTP** using the Node reference client (which has
WebCrypto regardless of context) — this isolates and proves the *protocol*. The
*phone-browser* path additionally requires `-tls`, per the constraint above.

---

## 5. Manual phone test procedure

On the Pi with a real phone on the same LAN:

1. **First run (no device paired):** the TV shows the **"Pair your phone"** QR
   automatically. (Over SSH you can also run `pitv-pair` to print the QR/URL.)
2. On the phone, scan the QR. Accept the one-time certificate warning. Name the
   device, tap **Pair**.
3. Verify: the connection dot turns **green**; the D-pad moves focus on the TV;
   **Home** returns to the launcher; typing forwards into a focused field. The TV's
   pairing QR closes on its own the moment the phone enrolls — the box is now locked.
4. **Add another device:** from the paired remote, tap **"＋ Add another device"** →
   the TV shows a fresh QR for ~90 s; scan it with a second phone. Confirm the box
   locks again afterward (`curl -s http://127.0.0.1:8090/api/pair/active` →
   `"active":false`).
5. **Revocation:** get the id from `curl -s http://127.0.0.1:8090/api/devices`, then
   `curl -s -X POST http://127.0.0.1:8090/api/devices/revoke -d '{"deviceId":"…"}'`
   (loopback). The phone disconnects and fails to reconnect until re-paired.
6. Sleep the phone, reopen — it should reconnect automatically.
7. **Negative:** open `https://<lan-ip>:8443/` on an **unpaired** phone → the remote
   shows but cannot control anything (no key, no auth).

---

## 6. Migration notes — deploying this slice to the physical Pi

- **Build:** `GOOS=linux GOARCH=arm64 go build -buildvcs=false -o pitv-daemon ./daemon`
  (Pi 4 64-bit). No cgo, pure stdlib — cross-compiles cleanly.
- **State paths:** move off `/tmp`. Use `-state /var/lib/pitv/devices.json`,
  `-cert /var/lib/pitv/cert.pem`, `-key /var/lib/pitv/key.pem`, `-profile /var/lib/pitv/chrome`.
  Ensure `/var/lib/pitv` is on persistent storage and owned by the `pitv` user (0700).
- **TLS on by default** on the Pi (`-tls`); keep CDP on loopback (unchanged).
- **mDNS:** run `avahi-daemon` and publish `pitv.local` so the QR URL is stable across
  DHCP changes; the cert already SANs `pitv.local`.
- **systemd:** `systemd/pitv.service` runs the daemon (managed Chromium). Drop `-debug`
  and `-allow-unauth-ws` — they must never ship. Add the `-tls`/`-state`/`-cert`/`-key`
  flags. The unit already restricts writable paths to `/var/lib/pitv`.
- **Chromium on labwc:** the TV-side browser loads `https://127.0.0.1:8090/grid.html`;
  for the local self-signed cert on loopback, add `--ignore-certificate-errors` **only**
  for that loopback origin, or import the cert into the system store.
- **Re-run the tests on-device:** `verify-security.sh` should pass unchanged; also
  re-run `istrusted-probe.js` to record real `uinput` behavior (see below).

---

## 7. Hardware validation status

The items that could only be settled on real hardware have been, on a Pi 4:

- **labwc + Chromium + CDP** together — working (Raspberry Pi OS with-desktop,
  Debian Trixie, arm64).
- **Hardware video decode** — YouTube (H.264 via UA + codec filter) and Jellyfin play
  with **0 dropped frames**; the V4L2/V3D decoder engages. VP9/AV1 have no hardware
  path, which is why PiTV forces H.264.
- **Widevine** — initializes at software **L3** → commercial DRM plays but is capped
  at SD (a licensing wall, not a bug). The non-DRM tier is the box's strength.
- **RAM** — comfortable headroom on 2 GB under a live stream + TLS + auth.
- **`isTrusted`** — all CDP-injected input is `isTrusted=true`; no `ydotool`/`uinput`
  fallback is needed.
- **Self-signed cert acceptance + pairing UX** — proven end-to-end (iPad + phone
  paired over TLS; first-run auto-QR onboarding validated on-device).
- **mDNS / `pitv.local`** — resolves; the cert SANs it, so the pairing URL is stable
  across DHCP changes.

Still open (product scope, not security): SoftAP Wi-Fi onboarding for headless setup,
a native player tier (Kodi) for local HEVC, and a pre-baked pi-gen image.
