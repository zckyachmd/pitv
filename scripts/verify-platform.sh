#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat >"$tmp/trixie" <<'EOF'
ID=debian
VERSION_ID="13"
VERSION_CODENAME=trixie
EOF
cat >"$tmp/bookworm" <<'EOF'
ID=debian
VERSION_ID="12"
VERSION_CODENAME=bookworm
EOF
cat >"$tmp/ubuntu" <<'EOF'
ID=ubuntu
VERSION_ID="24.04"
VERSION_CODENAME=noble
EOF

"$ROOT/scripts/check-platform.sh" "$tmp/trixie" arm64 >/dev/null
if "$ROOT/scripts/check-platform.sh" "$tmp/trixie" armhf >/dev/null 2>&1; then
  echo "32-bit architecture was accepted" >&2
  exit 1
fi
if "$ROOT/scripts/check-platform.sh" "$tmp/bookworm" arm64 >/dev/null 2>&1; then
  echo "Debian 12 was accepted" >&2
  exit 1
fi
if "$ROOT/scripts/check-platform.sh" "$tmp/ubuntu" arm64 >/dev/null 2>&1; then
  echo "Ubuntu was accepted" >&2
  exit 1
fi

echo "platform preflight fixtures passed (1 compatible, 3 rejected)"
