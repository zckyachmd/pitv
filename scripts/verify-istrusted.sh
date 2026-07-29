#!/usr/bin/env bash
# Measure event.isTrusted for CDP keyboard/mouse/touch vs page-JS events.
set -u
cd "$(dirname "$0")/.."
ROOT="$PWD"
CHROME="${CHROME:-google-chrome}"
PROFILE="$(mktemp -d /tmp/pitv-istrusted-XXXXXX)"

cleanup() {
  [ -n "${CHROME_PID:-}" ] && kill "$CHROME_PID" 2>/dev/null
  # reap any managed chrome for this profile without self-matching the shell
  pgrep -f "$PROFILE" | grep -vw "$$" | xargs -r kill 2>/dev/null
  rm -rf "$PROFILE"
}
trap cleanup EXIT

"$CHROME" \
  --headless=new --disable-gpu --no-first-run --no-default-browser-check \
  --user-data-dir="$PROFILE" \
  --remote-debugging-port=9222 --remote-allow-origins=* \
  "file://$ROOT/web/istrusted.html" >/dev/null 2>&1 &
CHROME_PID=$!

node "$ROOT/scripts/istrusted-probe.js"
