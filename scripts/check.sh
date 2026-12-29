#!/usr/bin/env bash
# Run every check. CI and developers use this one script.
#
#   scripts/check.sh
#
# gofmt, go vet and go test. The outside-in tests (tests/blackbox) run against a
# build with the release flags. Any failing step fails the script.
set -euo pipefail

if [ "$#" -ne 0 ]; then
  echo "usage: scripts/check.sh" >&2
  exit 1
fi
unset CDPATH
cd -- "$(dirname -- "$0")/.."

echo "== gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  printf 'Not formatted:\n%s\n' "$unformatted" >&2
  exit 1
fi
echo "== go vet"
go vet ./...

# Same flags as the release build. The probe is test only; never release it.
echo "== Build the program and the probe"
build_dir=$(mktemp -d)
# bash 3.2 (macOS) can exit 0 from a `set -u` error once a trap is set.
# So the trap fails unless the last step was reached.
ok=0
trap 'rm -rf "$build_dir"; [ "$ok" = 1 ] || exit 1' EXIT
CGO_ENABLED=0 go build -trimpath -o "$build_dir/factory" ./cmd/factory
go build -o "$build_dir/factory-probe" ./cmd/factory-probe

echo "== go test"
# -count=1: the test cache does not see a change to the program under test.
FACTORY_UNDER_TEST="$build_dir/factory" FACTORY_PROBE="$build_dir/factory-probe" go test -count=1 ./...
ok=1
