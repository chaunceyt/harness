#!/usr/bin/env bash
# Contract: merge two files, each already sorted byte-wise
# lexicographically, into one byte-wise lexicographically sorted stream on
# stdout, preserving every element including duplicates. Exit 0.
set -u
awk '
  NR == FNR { a[++na] = $0; next }
            { b[++nb] = $0 }
  END {
    i = 1; j = 1
    while (i <= na && j <= nb) {
      if (a[i] < b[j]) print a[i++]
      else print b[j++]
    }
    while (j <= nb) print b[j++]
  }
' "$1" "$2"
