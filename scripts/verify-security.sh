#!/usr/bin/env bash
# Automated security proof: pairing + control auth + negative paths.
# Runs the daemon in SECURE mode (no -allow-unauth-ws), managed headless so
# control has a real browser to act on. Short pairing TTL for the expiry test.
set -u
cd "$(dirname "$0")/.."
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="$(mktemp -d /tmp/pitv-sec-XXXXXX)"
STATE="$(mktemp /tmp/pitv-sec-devices-XXXXXX.json)"; rm -f "$STATE"
DAEMON_LOG="$(mktemp /tmp/pitv-sec-daemon-XXXXXX.log)"

cleanup() {
  [ -n "${DAEMON_PID:-}" ] && kill "$DAEMON_PID" 2>/dev/null
  pgrep -f "$PROFILE" | grep -vw "$$" | xargs -r kill 2>/dev/null
  rm -rf "$PROFILE" "$STATE" "$DAEMON_LOG"
}
trap cleanup EXIT

echo "== starting daemon in SECURE mode (managed headless, pair-ttl=2s) =="
"$ROOT/pitv-daemon" -web "$ROOT/web" \
  -launch-chrome -headless \
  -chrome "$CHROME" -profile "$PROFILE" \
  -state "$STATE" -pair-ttl 2s >"$DAEMON_LOG" 2>&1 &
DAEMON_PID=$!

# wait for readiness
for i in $(seq 1 100); do curl -sf http://127.0.0.1:8090/ready >/dev/null 2>&1 && break; sleep 0.2; done

echo "== origin validation (HTTP-level, before WS upgrade) =="
BAD=$(curl -s -o /dev/null -w "%{http_code}" -H "Origin: http://evil.example" http://127.0.0.1:8090/ws)
if [ "$BAD" = "403" ]; then echo "PASS  cross-origin WS upgrade rejected  — http=$BAD"; ORIGIN_OK=1
else echo "FAIL  cross-origin WS upgrade rejected  — http=$BAD"; ORIGIN_OK=0; fi

echo "== loopback-only admin endpoints (reachability from non-loopback is a Pi test) =="
NEWPAIR=$(curl -s -o /dev/null -w "%{http_code}" -X POST http://127.0.0.1:8090/api/pair/new)
echo "   (loopback /api/pair/new -> $NEWPAIR; expect 200 from 127.0.0.1)"

echo "== running security verifier =="
node "$ROOT/scripts/verify-security.js"
RC=$?

echo
echo "== audit log sample (identities + event types only; no secrets) =="
grep "AUDIT" "$DAEMON_LOG" | grep -E "enroll_ok|device_revoke|ws_auth_ok|ws_action_reject|pair_new" | head -8 | sed 's/^/   /'

# Fold the origin check into the exit status.
if [ "${ORIGIN_OK:-0}" != "1" ]; then RC=1; fi
exit $RC
