#!/usr/bin/env bash
# Mint a one-use pairing token and show the QR/URL to scan on the phone.
# Run this ON the daemon host (it calls the loopback-only /api/pair/new).
# Phone trust must already be provisioned; this helper never bypasses TLS checks.
set -u
HTTPS_PORT="${1:-8443}"   # phone-facing TLS port
LOOPBACK_PORT="${LOOPBACK_PORT:-8090}"  # loopback HTTP port for minting
PITV_HOSTNAME="${PITV_HOSTNAME:-}"
if [ -z "$PITV_HOSTNAME" ]; then
  echo "Set PITV_HOSTNAME to the certificate's trusted hostname before minting a pairing QR." >&2
  exit 2
fi

# Mint over loopback HTTP (admin endpoint is loopback-only anyway).
RESP=$(curl --fail --silent --show-error -X POST "http://127.0.0.1:${LOOPBACK_PORT}/api/pair/new" 2>/dev/null || true)

EID=$(printf '%s' "$RESP" | sed -n 's/.*"enrollId":"\([^"]*\)".*/\1/p')
SEC=$(printf '%s' "$RESP" | sed -n 's/.*"enrollSecret":"\([^"]*\)".*/\1/p')
if [ -z "$EID" ] || [ -z "$SEC" ]; then
  echo "Failed to mint pairing token. Is the daemon running with its loopback admin endpoint?" >&2
  exit 1
fi

URL="https://${PITV_HOSTNAME}:${HTTPS_PORT}/#pair=${EID}.${SEC}"
echo "== Pair a phone (token valid ~90s, one use) =="
echo "   $URL"
echo
if command -v qrencode >/dev/null; then
  qrencode -t ANSIUTF8 "$URL"
else
  echo "(install 'qrencode' for a scannable code; otherwise open the URL on the phone)"
fi
echo
echo "Scan only after the phone validates the configured certificate and hostname."
