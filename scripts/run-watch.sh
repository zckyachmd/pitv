#!/usr/bin/env bash
# Headful "watch it live" mode. Opens the TV surface fullscreen on THIS machine
# and prints the URL to open on your phone (same LAN) to drive it.
#
# This is beepboop standing in for the Pi: the CDP input path is identical.
set -u
cd "$(dirname "$0")/.."
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="/tmp/pitv-watch-profile"
mkdir -p "$PROFILE"

cleanup() {
  [ -n "${CHROME_PID:-}" ] && kill "$CHROME_PID" 2>/dev/null
  [ -n "${DAEMON_PID:-}" ] && kill "$DAEMON_PID" 2>/dev/null
}
trap cleanup EXIT

LANIP=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{print $7; exit}')
echo "== PiTV — live watch (secure: TLS + device pairing) =="
echo "   TV surface opens fullscreen here; drive it from a paired phone."
echo "   After it's up, run:  scripts/pair.sh   to mint a pairing QR."
echo

# Secure mode: self-signed TLS (WebCrypto needs a secure context on the phone).
"$ROOT/pitv-daemon" -web "$ROOT/web" -tls \
  -cert /tmp/pitv-watch-cert.pem -key /tmp/pitv-watch-key.pem \
  -state /tmp/pitv-watch-devices.json \
  -launcher "https://127.0.0.1:8090/grid.html" &
DAEMON_PID=$!
sleep 0.4

# TV-side Chromium loads the daemon's own https launcher; --ignore-certificate-errors
# is acceptable ONLY for this local, self-issued cert on loopback.
"$CHROME" \
  --kiosk --disable-gpu --no-first-run --no-default-browser-check \
  --user-data-dir="$PROFILE" \
  --remote-debugging-port=9222 --remote-allow-origins=* \
  --ignore-certificate-errors \
  "https://127.0.0.1:8090/grid.html" >/dev/null 2>&1 &
CHROME_PID=$!

echo "TV surface is up (fullscreen). Open the phone URL above and press the D-pad."
echo "Ctrl-C to stop."
wait $DAEMON_PID
