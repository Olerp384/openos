#!/usr/bin/env bash
# Ensures cgroup v2 resource limits from config.json are applied and cleaned up (80 pts).

set -euo pipefail

TEST_NAME="Cgroup resource limits applied"
TEST_POINTS=80
TEST_LEVEL="advanced"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id cg_path mem_limit pid_limit cpu_limit state_file
    bundle="$(create_bundle "cgroup-limits" /bin/sh -c "sleep 1000")"

    python3 - "$bundle/config.json" <<'PY'
import json
import sys

config_path = sys.argv[1]
with open(config_path, "r", encoding="utf-8") as fh:
    cfg = json.load(fh)
linux = cfg.setdefault("linux", {})
resources = linux.setdefault("resources", {})
resources["memory"] = {"limit": 33554432, "reservation": None, "swap": None}
resources["pids"] = {"limit": 16}
resources["cpu"] = {"shares": 1024, "quota": 50000, "period": 100000, "cpus": "", "mems": ""}
with open(config_path, "w", encoding="utf-8") as fh:
    json.dump(cfg, fh, indent=2)
PY

    id="$(new_container_id "cglimit")"
    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    state_file="$(container_state_path "$id")"
    cg_path="$(python3 - "$state_file" <<'PY'
import json
import sys
with open(sys.argv[1], "r", encoding="utf-8") as fh:
    data = json.load(fh)
print(data.get("data", {}).get("minioci.cgroup", ""))
PY
)"
    cg_path="${cg_path%$'\n'}"
    [[ -n "$cg_path" ]] || die "state missing minioci.cgroup path"

    mem_limit="$(cat "$cg_path/memory.max" 2>/dev/null)"
    pid_limit="$(cat "$cg_path/pids.max" 2>/dev/null)"
    cpu_limit="$(cat "$cg_path/cpu.max" 2>/dev/null)"
    assert_eq "33554432" "$mem_limit" "memory.max should reflect config limit"
    assert_eq "16" "$pid_limit" "pids.max should reflect config limit"
    assert_eq "50000 100000" "$cpu_limit" "cpu.max should reflect quota/period"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"

    local waited=0
    while [[ -d "$cg_path" && $waited -lt 50 ]]; do
        sleep 0.1
        waited=$((waited + 1))
    done
    if [[ -d "$cg_path" ]]; then
        die "cgroup directory still present after delete"
    fi
}

run_test "$@"
