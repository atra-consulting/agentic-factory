#!/usr/bin/env bash
# Run every check. CI and developers use this one script.
#
#   scripts/check.sh          all checks
#   scripts/check.sh python   Python tests, including the outside-in tests on the Python program
#   scripts/check.sh go       gofmt, go vet, go test, outside-in tests on the Go program
#
# Any failing step fails the script.
set -euo pipefail

# The ported parts (ADR-0035). Add a module when its commands are ported.
GO_MODULES=(test_version test_usage 'test_config*' test_formats test_parity test_connections test_guard test_fetch test_guard_parity test_agent test_proxy test_check test_run_tests test_publish test_failure test_init test_doctor test_workflow test_setup_parity)

check_python() {
  echo "== Python tests"
  # A leftover variable would point these tests at another program.
  env -u FACTORY_UNDER_TEST -u FACTORY_PROBE python3 -I -m unittest discover -s tests -t .
}

check_go() {
  local unformatted module
  echo "== gofmt"
  unformatted=$(gofmt -l .)
  if [ -n "$unformatted" ]; then
    printf 'Not formatted:\n%s\n' "$unformatted" >&2
    exit 1
  fi
  echo "== go vet"
  go vet ./...
  echo "== go test"
  # -count=1: the tests in tests/blackbox build the program, and the test cache
  # does not see a change to it.
  go test -count=1 ./...

  # Same flags as the release build. The probe is test only; never release it.
  echo "== Build the Go program and the probe"
  build_dir=$(mktemp -d)
  # bash 3.2 (macOS) can exit 0 from a `set -u` error once a trap is set.
  # So the trap fails unless the last step was reached.
  go_ok=0
  trap 'rm -rf "$build_dir"; [ "$go_ok" = 1 ] || exit 1' EXIT
  CGO_ENABLED=0 go build -trimpath -o "$build_dir/factory" ./cmd/factory
  go build -o "$build_dir/factory-probe" ./cmd/factory-probe

  for module in "${GO_MODULES[@]}"; do
    echo "== Outside-in tests on the Go program: $module"
    FACTORY_UNDER_TEST="$build_dir/factory" FACTORY_PROBE="$build_dir/factory-probe" \
      python3 -I -m unittest discover -s tests -t . -p "$module.py"
  done
  go_ok=1
}

usage() {
  echo "usage: scripts/check.sh [python|go]" >&2
  exit 1
}

[ "$#" -le 1 ] || usage
unset CDPATH
cd -- "$(dirname -- "$0")/.."

case "${1-all}" in
  all) check_python; check_go ;;
  python) check_python ;;
  go) check_go ;;
  *) usage ;;
esac
