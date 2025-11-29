#!/usr/bin/env bash
# Bonus: ensures multiple containers can run concurrently without interfering (30 pts).

set -euo pipefail

TEST_NAME="Parallel containers stay isolated"
TEST_POINTS=30
TEST_LEVEL="bonus"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle_a bundle_b id_a id_b marker_a marker_b
    bundle_a="$(create_bundle "parallel-a" /bin/sh -c "echo alpha > /alpha.txt; sleep 1000")"
    bundle_b="$(create_bundle "parallel-b" /bin/sh -c "echo beta > /beta.txt; sleep 1000")"
    marker_a="${bundle_a}/rootfs/alpha.txt"
    marker_b="${bundle_b}/rootfs/beta.txt"

    id_a="$(new_container_id "parallel-a")"
    id_b="$(new_container_id "parallel-b")"

    runc_lite run --bundle "$bundle_a" "$id_a"
    runc_lite run --bundle "$bundle_b" "$id_b"

    wait_for_file "$marker_a" 5 || die "alpha marker missing"
    wait_for_file "$marker_b" 5 || die "beta marker missing"

    assert_eq "running" "$(read_state_json "$id_a" status)" "container A should be running"
    assert_eq "running" "$(read_state_json "$id_b" status)" "container B should be running"

    runc_lite kill --signal KILL "$id_a"
    runc_lite kill --signal KILL "$id_b"

    runc_lite delete "$id_a"
    runc_lite delete "$id_b"
}

run_test "$@"
