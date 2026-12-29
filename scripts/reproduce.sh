#!/usr/bin/env bash
# Build the release files twice, from two folders, each with an empty build
# cache, and compare them (ADR-0059).
#
#   scripts/reproduce.sh <version> <dir>
#
# <dir> gets the files, as from scripts/build.sh. It must not exist.
set -euo pipefail

[ "$#" -eq 2 ] || { echo "usage: scripts/reproduce.sh <version> <dir>" >&2; exit 1; }
unset CDPATH
root=$(cd -- "$(dirname -- "$0")/.." && pwd)

tmp=$(mktemp -d)
# bash 3.2 (macOS) can exit 0 from a `set -u` error once a trap is set.
ok=0
trap 'rm -rf "$tmp"; [ "$ok" = 1 ] || exit 1' EXIT

GOCACHE="$tmp/cache1" "$root/scripts/build.sh" "$1" "$2"
mkdir "$tmp/second"
cp -R "$root/go.mod" "$root/go.sum" "$root/cmd" "$root/internal" "$root/scripts" "$tmp/second/"
GOCACHE="$tmp/cache2" "$tmp/second/scripts/build.sh" "$1" "$tmp/again"
diff -r "$2" "$tmp/again"
echo "reproduce.sh: both builds give the same bytes"
ok=1
