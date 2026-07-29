#!/usr/bin/env bash
# Automated crash-recovery + Home-invariant proof.
# The daemon runs in MANAGED mode: it owns Chromium, watches it, and recovers it.
set -u
cd "$(dirname "$0")/.."
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="$(mktemp -d /tmp/pitv-recov-XXXXXX)"
DAEMON_LOG="$(mktemp /tmp/pitv-recov-daemon-XXXXXX.log)"

cleanup() {
  [ -n "${DAEMON_PID:-}" ] && kill "$DAEMON_PID" 2>/dev/null
  # Chromium runs in its own process group (survives daemon kill) — reap it.
  pkill -f "$PROFILE" 2>/dev/null
  rm -rf "$PROFILE"
}
trap cleanup EXIT

echo "== starting daemon in MANAGED mode (owns+watches Chromium) =="
# -allow-unauth-ws: this suite tests crash recovery, not auth (see verify-security.sh).
"$ROOT/pitv-daemon" -web "$ROOT/web" \
  -launch-chrome -headless -debug -allow-unauth-ws \
  -chrome "$CHROME" -profile "$PROFILE" >"$DAEMON_LOG" 2>&1 &
DAEMON_PID=$!

echo "== running recovery verifier (phone + fault injector) =="
node "$ROOT/scripts/verify-recovery.js"
RC=$?

echo
echo "== daemon log (recovery events) =="
grep -E "RECOVER|connected|managed" "$DAEMON_LOG" | sed 's/^/   /'
rm -f "$DAEMON_LOG"
exit $RC
