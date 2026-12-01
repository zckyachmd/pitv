#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 1 ] || [ ! -x "$1" ]; then
  echo "usage: check-arm64-elf.sh executable" >&2
  exit 2
fi

header="$(od -An -tx1 -N20 -- "$1" | tr -d ' \n')"
if [[ "${header:0:8}" != 7f454c46 || "${header:8:2}" != 02 ||
  "${header:10:2}" != 01 || "${header:36:4}" != b700 ]]; then
  echo "expected a little-endian 64-bit ARM64 ELF executable" >&2
  exit 1
fi
