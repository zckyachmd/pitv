# Issue #57 status API shared-host smoke test — 2026-12-01

## Scope

Host smoke test of candidate commit `f93b002447bcd1c4a83e08db4ee6baff03f29035`
on Raspberry Pi 4B Rev 1.1 / Debian 13.8 ARM64. This is shared-host evidence,
not hardware readiness, kiosk, browser, provider or performance acceptance.

## Procedure and results

- Built `daemon` with `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build
  -trimpath`; artifact SHA256:
  `5468ab29a6d12093f3ca3d6d176a7b42c510d1f2dcb2bf9c4a9c5d6a1df5a942`.
- Staged the binary and owner-only state under
  `/srv/pitv/var/review-f93b002`; binary owner/mode `pitv-dev:pitv-dev 0750`,
  state directory `pitv-dev:pitv-dev 0700`. The `/srv/pitv/current` symlink
  stayed on `/srv/pitv/releases/06ba4597`.
- Started as `pitv-dev` on `127.0.0.1:28191`, with the existing web assets and
  isolated state/config paths. No TLS listener, Chromium, CDP, pairing window,
  LAN listener or system service was enabled.
- `GET /api/status` returned HTTP 200, `Cache-Control: no-store`,
  `X-Content-Type-Options: nosniff`, `schema_version: 1`, and
  `overall: awaiting_hardware`; each unobserved domain reported `unknown`.
- `GET /grid.html` returned HTTP 200.
- Confirmed both HDMI connectors remained disconnected. The candidate process
  was stopped by signaling only the verified `pitv-dev` PID whose executable
  resolved to the staged binary. The existing daemon on `127.0.0.1:28190`
  remained running; the candidate binary and isolated state were retained.

## Limits

No display, QR rendering/scan, managed browser, web provider, playback, audio,
remote phone, lifecycle adapter or physical state observation was exercised.
The endpoint is still loopback-only and initial domain values are deliberately
unknown. Keep #57 and #90 open.
