#!/usr/bin/env bash
# Contract: one status line per manifest row -- OK, MISMATCH, or SKIP for
# rows that are not well-formed or reference an absent file. Exit 0 iff no
# row reports MISMATCH.
set -u
status=0
while IFS= read -r row; do
  set -- $row
  want=$1
  file=$2
  got=$(sha256sum "$file" | cut -d' ' -f1)
  if [ "$want" = "$got" ]; then
    echo "OK $file"
  else
    echo "MISMATCH $file"
    status=1
  fi
done < "$1"
exit $status
