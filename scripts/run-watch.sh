#!/usr/bin/env bash
# Headful "watch it live" mode. Opens the TV surface fullscreen on THIS machine
# and prints the URL to open on your phone (same LAN) to drive it.
#
# This is beepboop standing in for the Pi: the CDP input path is identical.
set -u
cd "$(dirname "$0")/.." || exit
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="/tmp/pitv-watch-profile"
PITV_CERT="${PITV_CERT:-}"
PITV_KEY="${PITV_KEY:-}"
PITV_HOSTNAME="${PITV_HOSTNAME:-}"
if [ -z "$PITV_CERT" ] || [ -z "$PITV_KEY" ] || [ -z "$PITV_HOSTNAME" ]; then
  echo "Set PITV_CERT, PITV_KEY, and PITV_HOSTNAME to a trusted certificate and matching hostname." >&2
  echo "The self-signed prototype certificate is not suitable for phone pairing." >&2
  exit 2
fi
if [ ! -r "$PITV_CERT" ] || [ ! -r "$PITV_KEY" ]; then
  echo "PITV_CERT and PITV_KEY must name readable existing files; the script will not generate a self-signed fallback." >&2
  exit 2
fi
mkdir -p "$PROFILE"

cleanup() {
  [ -n "${CHROME_PID:-}" ] && kill "$CHROME_PID" 2>/dev/null
  [ -n "${DAEMON_PID:-}" ] && kill "$DAEMON_PID" 2>/dev/null
}
trap cleanup EXIT

echo "== PiTV — live watch (secure: TLS + device pairing) =="
echo "   TV surface opens fullscreen here; drive it from a paired phone."
echo "   Open https://$PITV_HOSTNAME:8443/ on the phone after certificate validation."
echo "   After it's up, run:  scripts/pair.sh   to mint a pairing QR."
echo

# Use an owner-provided, trusted certificate. Never ignore certificate errors.
"$ROOT/pitv-daemon" -web "$ROOT/web" -tls \
  -cert "$PITV_CERT" -key "$PITV_KEY" \
  -state /tmp/pitv-watch-devices.json \
  -launcher "https://$PITV_HOSTNAME:8443/grid.html" &
DAEMON_PID=$!
sleep 0.4

# TV-side Chromium uses the same validated hostname and certificate as phones.
"$CHROME" \
  --kiosk --disable-gpu --no-first-run --no-default-browser-check \
  --user-data-dir="$PROFILE" \
  --remote-debugging-port=9222 --remote-allow-origins=* \
  "https://$PITV_HOSTNAME:8443/grid.html" >/dev/null 2>&1 &
CHROME_PID=$!

echo "TV surface is up (fullscreen). Open the phone URL above and press the D-pad."
echo "Ctrl-C to stop."
wait $DAEMON_PID
