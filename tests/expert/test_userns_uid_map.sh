#!/usr/bin/env bash
# Validates user-namespace support by mapping container UID 0 to the caller UID (70 pts).

set -euo pipefail

TEST_NAME="User namespaces expose expected UID map"
TEST_POINTS=70
TEST_LEVEL="expert"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id pid uid_map gid_map host_uid host_gid
    host_uid="$(id -u)"
    host_gid="$(id -g)"

    bundle="$(create_bundle "userns" /bin/sh -c "sleep 1000")"

    python3 - "$bundle/config.json" "$host_uid" "$host_gid" <<'PY'
import json
import sys

config_path = sys.argv[1]
host_uid = int(sys.argv[2])
host_gid = int(sys.argv[3])
with open(config_path, "r", encoding="utf-8") as fh:
    cfg = json.load(fh)
linux = cfg.setdefault("linux", {})
ns = linux.setdefault("namespaces", [])
if not any(entry.get("type") == "user" for entry in ns):
    ns.append({"type": "user"})
linux["uidMappings"] = [{"containerID": 0, "hostID": host_uid, "size": 1}]
linux["gidMappings"] = [{"containerID": 0, "hostID": host_gid, "size": 1}]
with open(config_path, "w", encoding="utf-8") as fh:
    json.dump(cfg, fh, indent=2)
PY

    id="$(new_container_id "userns")"
    runc_lite create --rootless --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    pid="$(read_state_json "$id" pid)"
    [[ "$pid" -gt 0 ]] || die "state missing pid"

    local uid_map_path="/proc/${pid}/uid_map"
    local gid_map_path="/proc/${pid}/gid_map"
    if ! uid_map="$(head -n1 "$uid_map_path" 2>/dev/null)"; then
        die "uid_map not readable (user namespaces unsupported?)"
    fi
    if ! gid_map="$(head -n1 "$gid_map_path" 2>/dev/null)"; then
        die "gid_map not readable"
    fi

    read -r c_uid h_uid size <<<"$uid_map"
    [[ "$c_uid" -eq 0 && "$h_uid" -eq "$host_uid" && "$size" -eq 1 ]] || die "unexpected uid_map: $uid_map"
    read -r c_gid h_gid gsize <<<"$gid_map"
    [[ "$c_gid" -eq 0 && "$h_gid" -eq "$host_gid" && "$gsize" -eq 1 ]] || die "unexpected gid_map: $gid_map"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
}

run_test "$@"
