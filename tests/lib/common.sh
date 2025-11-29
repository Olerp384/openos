#!/usr/bin/env bash
# Shared helpers for the runc-lite/minioci integration tests.

set -euo pipefail

TEST_LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TEST_ROOT_DIR="$(cd "${TEST_LIB_DIR}/.." && pwd)"

RUNC_LITE_BIN="${RUNC_LITE_BIN:-runc-lite}"
RUNC_LITE_LOG_LEVEL="${RUNC_LITE_LOG_LEVEL:-warn}"
TEST_TIMEOUT="${TEST_TIMEOUT:-20}"
PRESERVE_TEST_TMP="${PRESERVE_TEST_TMP:-0}"

_TEST_TMPDIR=""
TEST_RUNTIME_ROOT=""
TEST_CGROUP_ROOT=""
TEST_CGROUP_ROOT_TEMP=0
TEST_CGROUP_ROOT_MOUNTED=0
TEST_NAME="${TEST_NAME:-}"
TEST_POINTS="${TEST_POINTS:-0}"
TEST_LEVEL="${TEST_LEVEL:-unknown}"

log() {
    printf '[%(%H:%M:%S)T] %s\n' -1 "$*"
}

die() {
    log "ERROR: $*"
    exit 1
}

require_command() {
    local bin="$1"
    if ! command -v "$bin" &>/dev/null; then
        die "required command $bin not found in PATH"
    fi
}

print_metadata() {
    cat <<EOF
name:${TEST_NAME}
points:${TEST_POINTS}
level:${TEST_LEVEL}
EOF
}

run_test() {
    if [[ "${1-}" == "--metadata" ]]; then
        print_metadata
        return 0
    fi
    [[ -n "$TEST_NAME" ]] || die "TEST_NAME must be set by the test script"
    [[ "$TEST_POINTS" -gt 0 ]] || die "TEST_POINTS must be >0 for ${TEST_NAME}"
    require_command "$RUNC_LITE_BIN"
    require_command busybox
    require_command python3
    prepare_test_env
    trap cleanup EXIT
    if ! type test_main &>/dev/null; then
        die "test_main function is not defined for ${TEST_NAME}"
    fi
    test_main "$@"
}

prepare_test_env() {
    _TEST_TMPDIR="$(mktemp -d "${TMPDIR:-/tmp}/runc-lite-test.XXXXXX")"
    TEST_WORKDIR="${_TEST_TMPDIR}/work"
    mkdir -p "$TEST_WORKDIR"
    TEST_RUNTIME_ROOT="${_TEST_TMPDIR}/runtime-root"
    mkdir -p "${TEST_RUNTIME_ROOT}"
    export TEST_RUNTIME_ROOT
    TEST_STATE_DIR="${TEST_RUNTIME_ROOT}/state"
    mkdir -p "$TEST_STATE_DIR"
    local suffix
    suffix="$(basename "$_TEST_TMPDIR")"
    if [[ -n "${RUNC_LITE_CGROUP_ROOT:-}" ]]; then
        TEST_CGROUP_ROOT="${RUNC_LITE_CGROUP_ROOT}"
        TEST_CGROUP_ROOT_TEMP=0
        TEST_CGROUP_ROOT_MOUNTED=0
        mkdir -p "$TEST_CGROUP_ROOT"
    else
        TEST_CGROUP_ROOT="${_TEST_TMPDIR}/cgroup-root"
        TEST_CGROUP_ROOT_TEMP=1
        mkdir -p "$TEST_CGROUP_ROOT"
        if ! mountpoint -q "$TEST_CGROUP_ROOT"; then
            if mount -t cgroup2 none "$TEST_CGROUP_ROOT"; then
                TEST_CGROUP_ROOT_MOUNTED=1
            else
                die "failed to mount private cgroup v2 hierarchy at $TEST_CGROUP_ROOT"
            fi
        fi
    fi
    enable_cgroup_controllers "$TEST_CGROUP_ROOT" cpu memory pids io
}

cleanup() {
    if [[ $TEST_CGROUP_ROOT_MOUNTED -eq 1 && -n "${TEST_CGROUP_ROOT}" ]]; then
        umount "${TEST_CGROUP_ROOT}" 2>/dev/null || true
    fi
    if [[ $TEST_CGROUP_ROOT_TEMP -eq 1 && -n "${TEST_CGROUP_ROOT}" && -d "${TEST_CGROUP_ROOT}" ]]; then
        # Best-effort removal; ignore failures due to busy files.
        find "${TEST_CGROUP_ROOT}" -maxdepth 1 -mindepth 1 -type d -print0 2>/dev/null | xargs -0r rm -rf --
        rmdir "${TEST_CGROUP_ROOT}" 2>/dev/null || true
    fi
    if [[ $PRESERVE_TEST_TMP -eq 1 ]]; then
        log "preserving ${_TEST_TMPDIR}"
        return
    fi
    if [[ -n "${_TEST_TMPDIR}" && -d "${_TEST_TMPDIR}" ]]; then
        rm -rf "${_TEST_TMPDIR}"
    fi
}

enable_cgroup_controllers() {
    local root="$1"
    shift || true
    [[ -d "$root" ]] || return 0
    local controllers_file="${root}/cgroup.controllers"
    local subtree_file="${root}/cgroup.subtree_control"
    [[ -w "$subtree_file" && -r "$controllers_file" ]] || return 0
    local available ctrl
    available="$(<"$controllers_file")"
    for ctrl in "$@"; do
        if grep -qw "$ctrl" <<<"$available"; then
            echo "+${ctrl}" >"$subtree_file" 2>/dev/null || true
        fi
    done
}

new_container_id() {
    local base="$1"
    base="${base//[^a-zA-Z0-9-]/-}"
    printf "%s-%s" "$base" "$(date +%s%N)"
}

runc_lite() {
    "$RUNC_LITE_BIN" \
        --root "$TEST_RUNTIME_ROOT" \
        --cgroup-root "$TEST_CGROUP_ROOT" \
        --log-level "$RUNC_LITE_LOG_LEVEL" \
        "$@"
}

assert_eq() {
    local expected="$1"
    local actual="$2"
    local msg="${3:-values differ}"
    if [[ "$expected" != "$actual" ]]; then
        die "$msg (expected=$expected actual=$actual)"
    fi
}

wait_for_file() {
    local path="$1"
    local timeout="${2:-5}"
    local start
    start="$(date +%s)"
    while [[ ! -e "$path" ]]; do
        if (( $(date +%s) - start >= timeout )); then
            return 1
        fi
        sleep 0.1
    done
    return 0
}

create_busybox_rootfs() {
    local dest="$1"
    mkdir -p "${dest}"/{bin,etc,proc,sys,dev,tmp,var/run}
    local busybox_bin
    busybox_bin="$(command -v busybox)"
    cp "$busybox_bin" "${dest}/bin/busybox"
    local tool
    for tool in sh ash cat echo ls ps sleep uname ln mkdir rm touch env mount; do
        ln -sf busybox "${dest}/bin/${tool}"
    done
    cat >"${dest}/etc/passwd" <<'EOF'
root:x:0:0:root:/root:/bin/sh
EOF
    cat >"${dest}/etc/group" <<'EOF'
root:x:0:
EOF
    touch "${dest}/etc/hosts"
}

generate_config() {
    local config_path="$1"
    local rootfs_rel="${2:-rootfs}"
    shift 2 || true
    if [[ $# -eq 0 ]]; then
        set -- /bin/sh -c "echo container"
    fi
    python3 - "$config_path" "$rootfs_rel" "$@" <<'PY'
import json
import os
import sys

cfg_path = sys.argv[1]
rootfs_rel = sys.argv[2]
args = sys.argv[3:]

base = {
    "ociVersion": "1.0.2",
    "process": {
        "args": args,
        "cwd": "/",
        "env": [
            "PATH=/bin:/sbin:/usr/bin:/usr/sbin",
            "TERM=xterm",
            "LANG=C"
        ],
        "user": {"uid": 0, "gid": 0, "additionalGids": [0]},
        "capabilities": {
            "bounding": [],
            "effective": [],
            "inheritable": [],
            "permitted": [],
            "ambient": []
        },
        "noNewPrivileges": False
    },
    "root": {"path": rootfs_rel, "readonly": False},
    "linux": {
        "namespaces": [
            {"type": "mount"},
            {"type": "pid"},
            {"type": "network"},
            {"type": "ipc"},
            {"type": "uts"},
            {"type": "cgroup"}
        ],
        "uidMappings": [],
        "gidMappings": [],
        "resources": {
            "cpu": {"shares": 1024, "quota": 0, "period": 100000},
            "memory": None,
            "pids": None
        },
        "seccomp": None
    },
    "annotations": {}
}

with open(cfg_path, "w", encoding="utf-8") as fh:
    json.dump(base, fh, indent=2)
PY
}

create_bundle() {
    local name="$1"
    shift
    local bundle="${TEST_WORKDIR}/${name}"
    mkdir -p "$bundle"
    local rootfs="${bundle}/rootfs"
    create_busybox_rootfs "$rootfs"
    generate_config "${bundle}/config.json" "rootfs" "$@"
    echo "$bundle"
}

container_state_path() {
    local id="$1"
    echo "${TEST_RUNTIME_ROOT}/state/${id}/state.json"
}

read_state_json() {
    local id="$1"
    local field="$2"
    python3 - "$id" "$field" <<'PY'
import json
import os
import sys

rid, field = sys.argv[1], sys.argv[2]
root = os.environ.get("TEST_RUNTIME_ROOT")
path = os.path.join(root, "state", rid, "state.json")
with open(path, "r", encoding="utf-8") as fh:
    data = json.load(fh)
parts = field.split(".")
for part in parts:
    if isinstance(data, dict):
        data = data.get(part)
    else:
        data = None
        break
if data is None:
    sys.exit(1)
if isinstance(data, (int, float)):
    print(data)
else:
    print(str(data))
PY
}

require_state_file() {
    local id="$1"
    if [[ ! -f "$(container_state_path "$id")" ]]; then
        die "state file missing for container $id"
    fi
}
