#!/usr/bin/env bash
# Build the release files. CI and developers use this one script (ADR-0059).
#
#   scripts/build.sh <version> <dir>
#
# <version> is X.Y.Z, or `dev` for the version in the source.
# <dir> must not exist. It gets the four files and SHA256SUMS.
#
# The same commit and Go version give the same bytes.
set -euo pipefail
export LC_ALL=C

fail() {
  echo "build.sh: $1" >&2
  exit 1
}

[ "$#" -eq 2 ] || fail "usage: scripts/build.sh <version> <dir>"
version=$1
out=$2
ldflags="-buildid="
if [ "$version" != dev ]; then
  form='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
  [[ $version =~ $form ]] || fail "the version must be X.Y.Z or dev"
  ldflags="$ldflags -X github.com/atra-consulting/ksilz-atra-agent-factory/internal/cli.version=$version"
fi
[ ! -e "$out" ] || fail "$out exists already"

# The user's Go settings must not change the bytes. The `go` on PATH is trusted.
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOFIPS140=off
export CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0
unset GOEXPERIMENT GOROOT GOTOOLDIR GOCACHEPROG

unset CDPATH
mkdir -p -- "$(dirname -- "$out")"
mkdir -- "$out"
out=$(cd -- "$out" && pwd)
cd -- "$(dirname -- "$0")/.."

wanted=go$(awk '$1 == "go" { print $2 }' go.mod)
got=$(go env GOVERSION)
[ "$got" = "$wanted" ] || fail "go.mod wants $wanted, this is $got"
# A changed module in the cache would change the bytes in both builds alike.
go mod download
go mod verify > /dev/null || fail "a module in the cache is not the one go.sum names"

files=()
for os in darwin linux; do
  for arch in amd64 arm64; do
    name=factory-$os-$arch
    GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="$ldflags" -o "$out/$name" ./cmd/factory
    files+=("$name")
  done
done

cd -- "$out"
if command -v sha256sum > /dev/null; then
  sha256sum "${files[@]}" > SHA256SUMS
else
  shasum -a 256 "${files[@]}" > SHA256SUMS
fi
cat SHA256SUMS
