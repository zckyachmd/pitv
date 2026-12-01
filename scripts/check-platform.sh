#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 2 ] || [ ! -r "$1" ]; then
  echo "usage: check-platform.sh os-release-file architecture" >&2
  exit 2
fi

os_release=$1
architecture=$2
id=$(sed -n 's/^ID=//p' "$os_release" | tr -d '"')
version=$(sed -n 's/^VERSION_ID=//p' "$os_release" | tr -d '"')
codename=$(sed -n 's/^VERSION_CODENAME=//p' "$os_release" | tr -d '"')

if [ "$architecture" != arm64 ]; then
  echo "unsupported architecture '$architecture'; PiTV requires ARM64" >&2
  exit 1
fi
if [ "$id" != debian ] || [ "$version" != 13 ] || [ "$codename" != trixie ]; then
  echo "unsupported OS (ID=$id VERSION_ID=$version VERSION_CODENAME=$codename); installer target is Debian 13 Trixie ARM64" >&2
  exit 1
fi

echo "compatible Debian 13 Trixie ARM64 base detected; Raspberry Pi image and runtime qualification remain separate"
