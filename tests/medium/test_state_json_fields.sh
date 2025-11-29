#!/usr/bin/env bash
# Medium rubric #8: verifies `runc-lite state` output includes required OCI fields (60 pts).

set -euo pipefail

TEST_NAME="State command outputs OCI fields"
TEST_POINTS=60
TEST_LEVEL="medium"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}" )" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle id json
    bundle="$(create_bundle "state-oci" /bin/sh -c "sleep 1000")"
    id="$(new_container_id "state")"

    runc_lite create --bundle "$bundle" "$id"
    runc_lite start "$id"
    sleep 0.2

    json="$(runc_lite state "$id")"
    if [[ -z "$json" ]]; then
        die "state command produced no output"
    fi

    # Validate required OCI fields including annotations and ociVersion.
    printf '%s\n' "$json" | python3 - "$bundle" <<'PY'
import json
import os
import sys

bundle = sys.argv[1]
payload = json.load(sys.stdin)
required = ["ociVersion", "id", "status", "pid", "bundle", "annotations"]
missing = [k for k in required if k not in payload]
if missing:
    raise SystemExit(f"missing keys: {missing}")
if payload["ociVersion"] != "1.0.2":
    raise SystemExit(f"unexpected ociVersion: {payload['ociVersion']}")
if payload["bundle"] != bundle:
    raise SystemExit(f"bundle mismatch: {payload['bundle']}")
if payload["id"] == "":
    raise SystemExit("id empty")
if payload["status"] not in ("created", "running", "stopped", "paused"):
    raise SystemExit(f"invalid status: {payload['status']}")
if payload["pid"] <= 0:
    raise SystemExit(f"pid <= 0 ({payload['pid']})")
annotations = payload["annotations"]
if not isinstance(annotations, dict):
    raise SystemExit("annotations is not an object")
if "minioci.rootless" not in annotations:
    raise SystemExit("missing minioci.rootless annotation")
PY

    runc_lite kill --signal TERM "$id"
    runc_lite delete "$id"
}

run_test "$@"
