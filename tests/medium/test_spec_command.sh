#!/usr/bin/env bash
# Medium rubric #7: verifies `runc-lite spec` generates a valid OCI config (60 pts).

set -euo pipefail

TEST_NAME="Spec command generates OCI config"
TEST_POINTS=60
TEST_LEVEL="medium"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}" )" && pwd)"
# shellcheck source=../lib/common.sh
source "${SCRIPT_DIR}/../lib/common.sh"

test_main() {
    local bundle config json_check
    bundle="${TEST_WORKDIR}/spec-bundle"
    mkdir -p "$bundle"

    runc_lite spec --bundle "$bundle"

    config="$bundle/config.json"
    [[ -f "$config" ]] || die "config.json missing after spec"
    [[ -d "$bundle/rootfs" ]] || die "rootfs directory missing after spec"

    python3 - "$config" <<'PY'
import json, sys
from pathlib import Path

cfg_path = Path(sys.argv[1])
with cfg_path.open('r', encoding='utf-8') as fh:
    data = json.load(fh)
assert data.get('ociVersion'), 'ociVersion missing'
proc = data.get('process')
assert proc and proc.get('args'), 'process.args missing'
root = data.get('root')
assert root and root.get('path'), 'root.path missing'
linux = data.get('linux')
assert linux and linux.get('namespaces'), 'linux.namespaces missing'
print('ok')
PY
}

run_test "$@"
