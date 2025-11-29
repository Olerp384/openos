#!/usr/bin/env bash
# Minimal rubric #5: verifies chroot isolation + /proc mount + /dev devices (80 pts).

set -euo pipefail

TEST_NAME="Rootfs isolation mounts /proc and devices"
TEST_POINTS=80
TEST_LEVEL="minimal"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id host_marker result_dir status_file
    bundle="$(create_bundle "rootfs-isolation" /bin/sh -c "sleep 1000")"
    result_dir="${bundle}/rootfs/result"
    mkdir -p "$result_dir"

cat >"${bundle}/rootfs/check.sh" <<'SH'
#!/bin/sh
set -eu
RESULT_DIR="/result"
PROC_OUT="$RESULT_DIR/proc.txt"
DD_LOG="$RESULT_DIR/dd.log"
ZERO_OUT="$RESULT_DIR/zero"
STATUS_FILE="$RESULT_DIR/status"
HOST_MARKER="__HOST_MARKER__"

if ! cat /proc/self/mountinfo >"$PROC_OUT"; then
    echo "no proc" >&2
    exit 10
fi
if ! busybox grep -q " /proc " "$PROC_OUT"; then
    echo "proc mount missing" >&2
    exit 11
fi
if [ ! -c /dev/null ]; then
    echo "/dev/null missing" >&2
    exit 12
fi
if ! busybox dd if=/dev/zero of="$ZERO_OUT" bs=1 count=1 status=none 2>"$DD_LOG"; then
    echo "/dev/zero not writable" >&2
    exit 13
fi
if [ -e "$HOST_MARKER" ]; then
    echo "host marker visible" >&2
    exit 14
fi
busybox echo ok >"$STATUS_FILE"
SH
    host_marker="${TEST_WORKDIR}/host-marker"
    echo "HOST" >"$host_marker"
    # Replace placeholder with actual host marker path
sed -i "s|__HOST_MARKER__|${host_marker}|g" "${bundle}/rootfs/check.sh"
chmod +x "${bundle}/rootfs/check.sh"

id="$(new_container_id "rootfs")"

cleanup_container() {
    if [[ -n "${id:-}" ]]; then
        runc_lite kill --signal KILL "$id" >/dev/null 2>&1 || true
        runc_lite delete "$id" >/dev/null 2>&1 || true
    fi
}
trap cleanup_container RETURN

runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    runc_lite exec "$id" /bin/sh /check.sh

    status_file="${result_dir}/status"
    [[ -f "$status_file" ]] || die "status file missing; exec likely failed"
    assert_eq "ok" "$(cat "$status_file")" "rootfs isolation checks failed"

    runc_lite kill --signal KILL "$id"
    runc_lite delete "$id"
    id=""
}

run_test "$@"
