#!/usr/bin/env bash
# Test suite runner for the runc-lite / minioci integration tests.

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TEST_DIR="${ROOT_DIR}/tests"

discover_tests() {
    find "$TEST_DIR" -mindepth 2 -maxdepth 2 -type f -name 'test_*.sh' ! -path '*/lib/*' | sort
}

parse_metadata() {
    local meta="$1"
    local key value
    declare -g TEST_META_NAME=""
    declare -g TEST_META_POINTS=0
    declare -g TEST_META_LEVEL="unknown"
    while IFS=':' read -r key value; do
        value="${value#"${value%%[![:space:]]*}"}"
        case "$key" in
        name) TEST_META_NAME="$value" ;;
        points) TEST_META_POINTS="$value" ;;
        level) TEST_META_LEVEL="$value" ;;
        esac
    done <<<"$meta"
}

mapfile -t tests < <(discover_tests)

if [[ ${#tests[@]} -eq 0 ]]; then
    echo "No tests found under ${TEST_DIR}"
    exit 1
fi

passes=0
failures=0
max_points=0
total_points=0

printf 'Running %d tests...\n\n' "${#tests[@]}"

for test in "${tests[@]}"; do
    meta="$($test --metadata)"
    parse_metadata "$meta"
    max_points=$((max_points + TEST_META_POINTS))
    printf '==> %-55s [%s pts, level: %s]\n' "${TEST_META_NAME}" "${TEST_META_POINTS}" "${TEST_META_LEVEL}"
    tmp_output="$(mktemp)"
    if bash "$test" >"$tmp_output" 2>&1; then
        passes=$((passes + 1))
        total_points=$((total_points + TEST_META_POINTS))
        printf '    [PASS] %s\n\n' "$test"
    else
        failures=$((failures + 1))
        printf '    [FAIL] %s\n' "$test"
        sed 's/^/        | /' "$tmp_output"
        printf '\n'
    fi
    rm -f "$tmp_output"
done

printf 'Summary: %d passed, %d failed, %d total\n' "$passes" "$failures" "${#tests[@]}"
printf 'Score: %d / %d points\n' "$total_points" "$max_points"

if [[ $failures -gt 0 ]]; then
    exit 1
fi
