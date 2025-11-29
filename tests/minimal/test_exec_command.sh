#!/usr/bin/env bash
# Minimal rubric #4: verifies `runc-lite exec` runs a new process inside the container rootfs (60 pts).

set -euo pipefail

TEST_NAME="Exec command runs inside container"
TEST_POINTS=60
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    require_command nsenter
    require_command chroot

    local bundle id marker
    bundle="$(create_bundle "exec-basic" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "exec")"
    marker="${bundle}/rootfs/exec-marker.txt"

    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    runc_lite exec "$id" /bin/sh -c "echo exec-success > /exec-marker.txt"

    [[ -f "$marker" ]] || die "exec did not create marker file"
    local content
    content="$(cat "$marker")"
    assert_eq "exec-success" "$content" "marker content mismatch"

    assert_eq "running" "$(read_state_json "$id" status)" "container should remain running"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
}

run_test "$@"
