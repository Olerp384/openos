#!/usr/bin/env bash
# Minimal rubric #1: verifies `runc-lite create` prepares bundle + state (50 pts).

set -euo pipefail

TEST_NAME="Create command stores state"
TEST_POINTS=50
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id state_path status rootfs
    bundle="$(create_bundle "create-only" /bin/sh -c "sleep 1")"
    id="$(new_container_id "create")"

    runc_lite create --bundle "$bundle" "$id"

    state_path="$(container_state_path "$id")"
    [[ -f "$state_path" ]] || die "state.json missing after create"
    status="$(read_state_json "$id" status)"
    assert_eq "created" "$status" "state should be 'created'"
    rootfs="$(read_state_json "$id" rootfsPath)"
    assert_eq "${bundle}/rootfs" "$rootfs" "state rootfs mismatch"

    if runc_lite create --bundle "$bundle" "$id" 2>/dev/null; then
        die "second create with same id should fail"
    fi

    runc_lite delete "$id" >/dev/null 2>&1 || true
}

run_test "$@"
