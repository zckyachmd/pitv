#!/usr/bin/env bash
# Automated, headless, no-eyes-needed proof of the input-injection path.
#   daemon  <--CDP 127.0.0.1:9222--  headless Chrome
#   verify.js (acts as the phone)  --WS-->  daemon
set -u
cd "$(dirname "$0")/.."
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="$(mktemp -d /tmp/pitv-proof-XXXXXX)"
DAEMON_LOG="$(mktemp /tmp/pitv-daemon-XXXXXX.log)"

cleanup() {
  [ -n "${CHROME_PID:-}" ] && kill "$CHROME_PID" 2>/dev/null
  [ -n "${DAEMON_PID:-}" ] && kill "$DAEMON_PID" 2>/dev/null
  rm -rf "$PROFILE"
}
trap cleanup EXIT

echo "== starting daemon (http+ws :8090, CDP client -> 127.0.0.1:9222) =="
# -allow-unauth-ws: this suite tests input injection, not auth (see verify-security.sh).
"$ROOT/pitv-daemon" -web "$ROOT/web" -allow-unauth-ws >"$DAEMON_LOG" 2>&1 &
DAEMON_PID=$!
sleep 0.4

echo "== launching headless Chrome (CDP on loopback) =="
# --remote-allow-origins is required by Chrome >=111 for non-browser CDP clients.
# Loopback-only; this is the proof harness, not the product exposure.
"$CHROME" \
  --headless=new --disable-gpu --no-first-run --no-default-browser-check \
  --user-data-dir="$PROFILE" \
  --remote-debugging-port=9222 \
  --remote-allow-origins=* \
  "http://127.0.0.1:8090/grid.html" >/dev/null 2>&1 &
CHROME_PID=$!

echo "== running verifier (simulated phone) =="
node "$ROOT/scripts/verify.js"
RC=$?

echo
echo "== daemon log =="
sed 's/^/   /' "$DAEMON_LOG"
rm -f "$DAEMON_LOG"
exit $RC
