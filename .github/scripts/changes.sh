#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prints which parts changed between two commits, as "probe=true" and "web=false" lines.
# Without a usable earlier commit, both count as changed.
#
# Usage: changes.sh BEFORE AFTER

set -euo pipefail

before="$1" after="$2"

for part in probe web; do
  changed=true
  if git cat-file -e "$before^{commit}" 2>/dev/null; then
    status=0
    git diff --quiet "$before" "$after" -- "$part/" || status=$?
    case "$status" in
      0) changed=false ;;
      1) ;;
      *) exit "$status" ;;
    esac
  fi
  echo "$part=$changed"
done
