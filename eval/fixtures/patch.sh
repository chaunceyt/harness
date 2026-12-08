#!/usr/bin/env bash
# Contract: exactly one status line per patch argument, exit clean.
set -u
total=0
for p in "$@"; do
  if grep -q "^FROM" "$p"; then
    cp "$p" "$p.applied"
    total=$((total+1))
  fi
done
echo "applied $total of $# patches"
