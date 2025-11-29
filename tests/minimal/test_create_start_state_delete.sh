#!/usr/bin/env bash
# Validates create/start/state/delete lifecycle management (80 pts).

set -euo pipefail

TEST_NAME="Lifecycle: create -> start -> delete"
TEST_POINTS=80
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id state_path status pid
    bundle="$(create_bundle "lifecycle" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "lifecycle")"

    runc_lite create --bundle "$bundle" "$id"
    state_path="$(container_state_path "$id")"
    [[ -f "$state_path" ]] || die "state file missing immediately after create"
    status="$(read_state_json "$id" status)"
    assert_eq "created" "$status" "state after create must be created"

    runc_lite start "$id"
    sleep 0.3
    require_state_file "$id"
    status="$(read_state_json "$id" status)"
    assert_eq "running" "$status" "state after start must be running"
    pid="$(read_state_json "$id" pid)"
    [[ "$pid" -gt 0 ]] || die "state pid should be > 0"

    if runc_lite delete "$id" >/dev/null 2>&1; then
        die "delete succeeded while container is still running"
    fi

    runc_lite kill --signal KILL "$id"

    local waited=0
    while [[ "$waited" -lt 50 ]]; do
        status="$(read_state_json "$id" status)"
        if [[ "$status" == "stopped" ]]; then
            break
        fi
        sleep 0.1
        waited=$((waited + 1))
    done
    assert_eq "stopped" "$status" "state should transition to stopped after kill"

    runc_lite delete "$id"
    if [[ -e "$state_path" ]]; then
        die "state directory still present after delete"
    fi
}

run_test "$@"
