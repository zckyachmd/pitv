# PiTV — Raspberry Pi 4 validation runbook

Run this **on the actual Pi 4 (2 GB)** after `install.sh` + reboot. It settles the
seven hardware-only unknowns that a dev box cannot. Until every **must-pass** item
here passes, the interaction architecture is **not proven** — only proven in a dev
environment. Record real results in the boxes.

## 0. Flash + first boot

1. Flash **Raspberry Pi OS Lite (64-bit, Bookworm)** with Raspberry Pi Imager.
   In the Imager **gear menu**: set your Wi-Fi SSID + password + country, set
   hostname `pitv`, enable SSH. (Your PSK stays local — never goes in the repo.)
2. Boot the Pi. Get the repo onto it (`git clone …` or `scp -r pitv-inputproof pitv@pitv.local:`).
3. `sudo bash scripts/install.sh` → `sudo reboot`.

| Check | Command / action | Pass criteria | Result |
|---|---|---|---|
| Online over Wi-Fi | `nmcli -t -f STATE general` | `connected` | ☐ |
| mDNS | from your laptop: `ping pitv.local` | resolves | ☐ |
| **Boots into launcher** | watch the TV | tile grid appears; **no login, desktop, cursor, console, or browser chrome** | ☐ |
| Cold boot time | stopwatch power→launcher | record (target ≤45 s) | ☐ |

If it drops to a console instead of the launcher: `cat /var/lib/pitv/daemon.log`
and `journalctl -b -u getty@tty1`.

## 1. Phone pairing + control (must-pass)

```
ssh pitv@pitv.local
pitv-pair                     # prints a QR + https URL
```

| Check | Action | Pass | Result |
|---|---|---|---|
| Cert acceptance | scan QR on phone; accept the one-time TLS warning | page loads over https | ☐ |
| WebCrypto works | tap **Pair**, name the phone | pairs without "needs HTTPS" error | ☐ |
| D-pad control | press arrows | focus moves on the TV | ☐ |
| Text entry | type in search | text appears on TV | ☐ |
| Home invariant | open an app, press **Home** | returns to launcher | ☐ |
| Reconnect | sleep phone ~30 s, reopen | reconnects automatically | ☐ |
| Revoke | `curl -sk https://127.0.0.1:8090/api/devices` → get id → `curl -sk -X POST https://127.0.0.1:8090/api/devices/revoke -d '{"deviceId":"…"}'` | phone disconnects, can't reconnect | ☐ |

## 2. Video playback — the decode reality (must-pass for the product story)

Open **chrome://gpu** (navigate the kiosk there via the phone, or check
`/var/lib/pitv/daemon.log`). Then play content and watch CPU/temp.

Terminal (over SSH), during 1080p playback:
```
top -d1            # watch chromium CPU across cores
vcgencmd measure_temp
vcgencmd get_throttled     # want 0x0
```

| Check | Action | Pass | Result |
|---|---|---|---|
| HW video decode present | chrome://gpu → "Video Decode: Hardware accelerated" | hardware, not software | ☐ |
| YouTube 1080p smooth | play a 1080p video (h264ify should force H.264) | no persistent dropped frames; CPU not pegged | ☐ |
| Jellyfin H.264 direct-play | play an H.264/AAC item from your server | smooth 1080p | ☐ |
| VP9 fallback behavior | note if a VP9-only video stutters | record (expected: software-decode stutter) | ☐ |

## 3. DRM / Widevine — the honest ceiling (record, don't expect miracles)

| Service | Action | Record actual result | Result |
|---|---|---|---|
| Widevine present | chrome://components → "Widevine Content Decryption Module" version ≠ 0 | version: ______ | ☐ |
| Netflix | log in (ChromeOS UA may be needed); play | plays? max res? ______ | ☐ |
| Prime Video | log in; play | plays? res? ______ | ☐ |
| Disney+ | log in; play | plays / Error 83? ______ | ☐ |
| Max / Peacock | try | expected: blocked — confirm | ☐ |
| Spotify | log in; play | expected: full quality | ☐ |

Expected per research: L3 → Netflix/Prime/Disney+ ~480p, Max/Peacock blocked. If
Widevine won't init under Wayland at all, note it (this is the biggest open risk).

## 4. Crash recovery on hardware (must-pass)

```
# kill the browser; the watchdog should relaunch it to the launcher, no reboot
pkill -9 -f 'user-data-dir=/var/lib/pitv/chrome'
```

| Check | Action | Pass | Result |
|---|---|---|---|
| Browser-crash recovery | run the kill above | launcher returns within a few seconds; phone still controls | ☐ |
| Renderer-hang recovery | play, then let a heavy page wedge, or `grep RECOVER /var/lib/pitv/daemon.log` after a natural hang | watchdog logs a recovery | ☐ |
| Daemon-crash recovery | `pkill -9 -x pitv-daemon` | autostart loop restarts it; kiosk returns | ☐ |

## 5. Memory pressure on 2 GB (must-pass)

```
free -m            # idle, then during a live DRM stream
cat /var/log/kern.log | grep -i 'oom\|killed process' || echo "no OOM"
```

| Check | Pass | Result |
|---|---|---|
| Idle RAM | record MB used (target ≤700) | ☐ |
| Active RAM (1 stream) | record; **no OOM kills** | ☐ |
| Sustained (30 min stream) | no OOM, no runaway growth | ☐ |

## 6. Thermal + stability

```
watch -n5 vcgencmd measure_temp     # during a 30-min stream
vcgencmd get_throttled              # 0x0 = never throttled
```

| Check | Pass | Result |
|---|---|---|
| Temp under sustained load | stays < ~80 °C (heatsink recommended) | ☐ |
| Throttling | `get_throttled` = 0x0 | ☐ |
| Wi-Fi reconnect | toggle router / `nmcli radio wifi off && on` | reconnects, kiosk recovers | ☐ |
| Power-loss | pull power mid-playback, repower | boots back to launcher; profiles/logins intact | ☐ |
| Long run | leave 12–24 h | still responsive; no leak/crash loop | ☐ |

## 7. Re-measure isTrusted with real input (optional)

The dev box showed all CDP input is `isTrusted=true`. If any streaming site rejects
CDP input (autoplay/EME gesture gate), only then evaluate a real `uinput` path:
```
scp scripts/istrusted-probe.js web/istrusted.html pitv@pitv.local:  # or use the repo copy
# launch chromium --remote-debugging-port=9222 on the Pi against istrusted.html and run the probe
```
Record the Pi's results. Do **not** add ydotool/uinput unless a real site demands it.

---

## What passing this unlocks

Only after the must-pass items pass on hardware:
1. **SoftAP Wi-Fi onboarding** slice (so others can flash-and-go without baked creds).
2. First-run setup UI + app-manifest/catalog system.
3. `pi-gen` image bake → the flashable `.img.xz`.

## Measured results — 2026-07-28 (Pi 4, headless over SSH)

Captured live off 192.168.1.122. Interactive/visual/physical rows still need a
human at the TV with the phone (playback smoothness, DRM logins, D-pad feel,
power-pull, long-run) and are left unchecked above.

| Item | Result | Verdict |
|---|---|---|
| §0 Online over Wi-Fi | `nmcli … general` = **connected** | ✅ |
| §3 Widevine present | pkg `libwidevinecdm0 4.10.2662.3`; CDM **4.10.3057.0** in profile | ✅ present (≠ 0) |
| §4 Browser-crash recovery | watchdog logged `RECOVER: complete (total recoveries=1)` on HW | ✅ |
| §5 RAM (launcher idle) | **601 MB used** / 1844 total, 1243 available (target ≤700) | ✅ |
| §5 OOM history | kern/journal grep for oom/killed = **none** | ✅ |
| §6 Temp (idle) | `vcgencmd measure_temp` = **39.9 °C** | ✅ (< 80) |
| §6 Throttling | `vcgencmd get_throttled` = **0x0** | ✅ never throttled |

Still open (need the human-in-the-loop / a live stream): §0 cold-boot time &
"boots into launcher" visual, §1 phone pairing UX rows (pairing itself already
proven, see mycelium #2093), §2 all playback/decode rows, §3 DRM service logins
& actual resolutions, §5 active/sustained RAM under a real stream, §6 sustained
thermal + Wi-Fi-toggle + power-loss + long-run.

### Launcher activation fix (2026-07-28)
OK/SELECT did nothing because `grid.html` was a proof surface (plain `<div>`
tiles, no activation) and `spatialnav.js` only handled the four arrows. Fixed:
`spatialnav.js` now synthesizes a `click()` on the focused element for Enter/OK
(native links/buttons/inputs keep their own Enter behavior), and grid tiles now
carry `data-url` + a click handler that navigates the kiosk to the app. HOME
returns to the launcher. Deployed + daemon restarted; pairing survived.

## What this does NOT cover

Anything above that fails is a real finding — log it, don't paper over it. Known
likely failures to expect and record rather than be surprised by: Widevine may not
initialize under Wayland; VP9/AV1 will software-decode; some services hard-block.
