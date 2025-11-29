#!/usr/bin/env bash
# Minimal rubric #6: verifies PID/mount/UTS namespaces behavior (90 pts).

set -euo pipefail

TEST_NAME="PID/Mount/UTS namespaces isolation"
TEST_POINTS=90
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    require_command ps

    local bundle id host_hostname
    bundle="$(create_bundle "ns-isolation" /bin/sh -c "sleep 1000")"
    python3 - "$bundle/config.json" <<'PY'
import json
import sys

cfg_path = sys.argv[1]
with open(cfg_path, "r", encoding="utf-8") as fh:
    cfg = json.load(fh)
caps = ["CAP_SYS_ADMIN"]
proc = cfg.setdefault("process", {})
cap_section = proc.setdefault("capabilities", {})
for key in ("bounding", "effective", "inheritable", "permitted", "ambient"):
    cap_section[key] = caps
with open(cfg_path, "w", encoding="utf-8") as fh:
    json.dump(cfg, fh, indent=2)
PY
    host_hostname="$(hostname)"

    cat >"${bundle}/rootfs/check-ns.sh" <<'SH'
#!/bin/sh
set -eu
RESULT_DIR="/result"
mkdir -p "$RESULT_DIR"
PID_FILE="$RESULT_DIR/pid.txt"
MOUNT_MARKER="$RESULT_DIR/mount"/touch
MOUNT_STATUS="$RESULT_DIR/mount-status"
HOSTNAME_FILE="$RESULT_DIR/hostname"
FAIL_FILE="$RESULT_DIR/fail"

busybox ps -o pid,comm > "$PID_FILE"
PID1="$(busybox awk 'NR==2 {print $1}' "$PID_FILE")"
if [ "$PID1" -ne 1 ]; then
    echo "init pid not 1" >"$FAIL_FILE"
    exit 10
fi
mkdir -p "$RESULT_DIR/mount"
if ! mount -t tmpfs tmpfs "$RESULT_DIR/mount"; then
    echo "tmpfs mount failed" >"$FAIL_FILE"
    exit 11
fi
busybox echo "mounted" >"$MOUNT_MARKER"
busybox echo "ok" >"$MOUNT_STATUS"
umount "$RESULT_DIR/mount"
if ! hostname container-test; then
    echo "sethostname failed" >"$FAIL_FILE"
    exit 12
fi
hostname >"$HOSTNAME_FILE"
SH
    chmod +x "${bundle}/rootfs/check-ns.sh"

    id="$(new_container_id "nsiso")"

    cleanup_container() {
        if [[ -n "${id:-}" ]]; then
            runc_lite kill --signal KILL "$id" >/dev/null 2>&1 || true
            runc_lite delete "$id" >/dev/null 2>&1 || true
        fi
    }
    trap 'cleanup_container; cleanup' EXIT

    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    runc_lite exec "$id" /bin/sh /check-ns.sh

    # PID namespace observation
    local pid_file="${bundle}/rootfs/result/pid.txt"
    [[ -f "$pid_file" ]] || die "pid output missing"
    local init_pid
    init_pid="$(awk 'NR==2 {print $1}' "$pid_file")"
    assert_eq "1" "$init_pid" "container init PID expected to be 1"

    # Mount namespace: container confirmed tmpfs mount, but host must not see it
    local mount_status="${bundle}/rootfs/result/mount-status"
    [[ -f "$mount_status" ]] || die "mount operation inside container failed"
    local mount_marker="${bundle}/rootfs/result/mount/touch"
    if [[ -f "$mount_marker" ]]; then
        die "tmpfs mount marker should not be visible on host"
    fi
    if mountpoint -q "${bundle}/rootfs/result/mount"; then
        die "tmpfs mount is visible to host"
    fi

    # UTS namespace: hostname change stays inside container
    local recorded_hostname
    recorded_hostname="$(cat "${bundle}/rootfs/result/hostname")"
    assert_eq "container-test" "$recorded_hostname" "hostname inside container mismatch"
    if [[ "$(hostname)" != "$host_hostname" ]]; then
        die "host hostname changed after container exec"
    fi

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
    id=""
}

run_test "$@"
