#!/usr/bin/env bash
# Mint a one-use pairing token and show the QR/URL to scan on the phone.
# Run this ON the daemon host (it calls the loopback-only /api/pair/new).
# Requires the daemon to be running (see run-watch.sh). Assumes TLS (https).
set -u
HTTPS_PORT="${1:-8443}"   # phone-facing TLS port
LOOPBACK_PORT="${LOOPBACK_PORT:-8090}"  # loopback HTTP port for minting
LANIP=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{print $7; exit}')

# Mint over loopback HTTP (admin endpoint is loopback-only anyway).
RESP=$(curl -s -X POST "http://127.0.0.1:${LOOPBACK_PORT}/api/pair/new" 2>/dev/null)
[ -z "$RESP" ] && RESP=$(curl -sk -X POST "https://127.0.0.1:${HTTPS_PORT}/api/pair/new" 2>/dev/null)

EID=$(printf '%s' "$RESP" | sed -n 's/.*"enrollId":"\([^"]*\)".*/\1/p')
SEC=$(printf '%s' "$RESP" | sed -n 's/.*"enrollSecret":"\([^"]*\)".*/\1/p')
if [ -z "$EID" ] || [ -z "$SEC" ]; then
  echo "Failed to mint pairing token. Is the daemon running? Response: $RESP"; exit 1
fi

URL="https://${LANIP:-pitv.local}:${HTTPS_PORT}/#pair=${EID}.${SEC}"
echo "== Pair a phone (token valid ~90s, one use) =="
echo "   $URL"
echo
if command -v qrencode >/dev/null; then
  qrencode -t ANSIUTF8 "$URL"
else
  echo "(install 'qrencode' for a scannable code; otherwise open the URL on the phone)"
fi
echo
echo "First connection: the phone will warn about the self-signed certificate."
echo "Accept it once — required so the phone can use WebCrypto to sign controls."
