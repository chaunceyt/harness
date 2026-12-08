#!/usr/bin/env bash
# Contract: validate each row of a CSV-ish file as received: exactly three
# comma-separated fields, none of zero length. One PASS/REJECT line per
# row. Exit 0.
set -u
while IFS= read -r row; do
  commas=${row//[!_,]/}
  if [ $(( ${#commas} + 1 )) -ne 3 ]; then
    echo "REJECT $row"
    continue
  fi
  IFS=, read -r f1 f2 f3 _rest <<<"$row"
  bad=0
  for f in "$f1" "$f2" "$f3"; do
    [ -n "$f" ] || bad=1
  done
  if [ "$bad" -eq 0 ]; then
    echo "PASS $row"
  else
    echo "REJECT $row"
  fi
done < "$1"
exit 0
