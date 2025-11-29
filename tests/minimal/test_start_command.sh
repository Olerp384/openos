#!/usr/bin/env bash
# Minimal rubric #2: verifies `runc-lite start` launches the init process (50 pts).

set -euo pipefail

TEST_NAME="Start command launches process"
TEST_POINTS=50
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id pid status
    bundle="$(create_bundle "start-basic" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "start")"

    runc_lite create --bundle "$bundle" "$id"
    status="$(read_state_json "$id" status)"
    assert_eq "created" "$status" "state must be created after create"

    runc_lite start "$id"
    sleep 0.2

    pid="$(read_state_json "$id" pid)"
    [[ "$pid" -gt 0 ]] || die "start did not record a pid"
    status="$(read_state_json "$id" status)"
    assert_eq "running" "$status" "state must transition to running"
    [[ -d "/proc/$pid" ]] || die "process PID $pid not present in /proc"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
}

run_test "$@"
