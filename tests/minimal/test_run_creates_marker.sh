#!/usr/bin/env bash
# Verifies that `runc-lite run` executes the OCI bundle payload inside the bundle rootfs (40 pts).

set -euo pipefail

TEST_NAME="Minimal run executes payload"
TEST_POINTS=40
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id marker
    bundle="$(create_bundle "run-basic" /bin/sh -c "echo integration > /marker.txt; sleep 0.1")"
    marker="${bundle}/rootfs/marker.txt"
    id="$(new_container_id "run-basic")"

    runc_lite run --bundle "$bundle" "$id"

    if ! wait_for_file "$marker" 5; then
        die "container did not create expected marker file"
    fi
    local content
    content="$(cat "$marker")"
    assert_eq "integration" "$content" "marker file contents mismatch"

    runc_lite kill "$id" >/dev/null 2>&1 || true
    runc_lite delete "$id" >/dev/null 2>&1 || true
}

run_test "$@"
