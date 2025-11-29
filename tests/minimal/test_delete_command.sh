#!/usr/bin/env bash
# Minimal rubric #3: verifies `runc-lite delete` removes state/cgroup only after stop (50 pts).

set -euo pipefail

TEST_NAME="Delete command cleans up state"
TEST_POINTS=50
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id state_path status cg_path waited
    bundle="$(create_bundle "delete-basic" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "delete")"

    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    state_path="$(container_state_path "$id")"
    require_state_file "$id"
    status="$(read_state_json "$id" status)"
    assert_eq "running" "$status" "container should be running"

    cg_path="${TEST_CGROUP_ROOT}/${id}"

    if runc_lite delete "$id" >/dev/null 2>&1; then
        die "delete succeeded while container running"
    fi

    runc_lite kill --signal KILL "$id"

    waited=0
    while [[ $waited -lt 50 ]]; do
        status="$(read_state_json "$id" status)"
        [[ "$status" == "stopped" ]] && break
        sleep 0.1
        waited=$((waited + 1))
    done
    assert_eq "stopped" "$status" "state must report stopped before delete"

    runc_lite delete "$id"

    if [[ -e "$state_path" ]]; then
        die "state directory still exists after delete"
    fi
    if [[ -n "$cg_path" && -d "$cg_path" ]]; then
        die "cgroup directory $cg_path still present after delete"
    fi
}

run_test "$@"
