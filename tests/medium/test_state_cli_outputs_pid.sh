#!/usr/bin/env bash
# Checks that `runc-lite state` emits OCI-compatible JSON (50 pts).

set -euo pipefail

TEST_NAME="State CLI reports OCI fields"
TEST_POINTS=50
TEST_LEVEL="medium"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id json pid reported_pid reported_status reported_bundle reported_rootfs
    bundle="$(create_bundle "state-cli" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "statecli")"

    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    json="$(runc_lite state "$id")"
    pid="$(read_state_json "$id" pid)"

    tmp_json="$(mktemp)"
    printf '%s\n' "$json" >"$tmp_json"
    readarray -t parsed < <(python3 - "$tmp_json" <<'PY'
import json
import sys
from pathlib import Path

payload = json.loads(Path(sys.argv[1]).read_text())
print(payload["pid"])
print(payload["status"])
print(payload["bundle"])
print(payload["rootfs"])
PY
)
    rm -f "$tmp_json"
    reported_pid="${parsed[0]}"
    reported_status="${parsed[1]}"
    reported_bundle="${parsed[2]}"
    reported_rootfs="${parsed[3]}"

    [[ "$reported_pid" -eq "$pid" ]] || die "state CLI pid mismatch"
    assert_eq "running" "$reported_status" "state CLI status mismatch"
    assert_eq "$bundle" "$reported_bundle" "state CLI bundle mismatch"
    assert_eq "${bundle}/rootfs" "$reported_rootfs" "state CLI rootfs mismatch"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
}

run_test "$@"
