#!/usr/bin/env bash
set -euo pipefail

THRESHOLD="${1:-7.0}"
BASE_REF="${BASE_REF:-origin/main}"
ARTIFACT_DIR="${ARTIFACT_DIR:-}"
PROJECT_ROOT="$(readlink -e "$(dirname "${BASH_SOURCE[0]}")/../")"
WORK_DIR="$(mktemp -d)"
BASE_DIR="${WORK_DIR}/base"
BASE_JSON="${WORK_DIR}/base.json"
CANDIDATE_JSON="${WORK_DIR}/candidate.json"
SUMMARY_FILE="${WORK_DIR}/security-summary.md"
RESULT_FILE="${WORK_DIR}/security-gate-result.json"
BASE_WORKTREE_ADDED=false

save_artifacts() {
    if [[ -z "${ARTIFACT_DIR}" ]]; then
        return
    fi
    mkdir -p "${ARTIFACT_DIR}" || return 1
    for file in "${BASE_JSON}" "${CANDIDATE_JSON}" "${SUMMARY_FILE}" "${RESULT_FILE}"; do
        if [[ -f "${file}" ]]; then
            cp "${file}" "${ARTIFACT_DIR}/$(basename "${file}")" || return 1
        fi
    done
}

cleanup() {
    local status=0
    save_artifacts || status=1
    if [[ "${BASE_WORKTREE_ADDED}" == true ]]; then
        git worktree remove --force "${BASE_DIR}" >/dev/null || status=1
    fi
    rm -rf "${WORK_DIR}" || status=1
    return "${status}"
}
trap cleanup EXIT INT TERM

BASE_SHA="$(git merge-base "${BASE_REF}" HEAD)"
git worktree add --detach "${BASE_DIR}" "${BASE_SHA}" >/dev/null
BASE_WORKTREE_ADDED=true

# Exit codes: 0 gate passed, 1 gate rejected, 2 scan or gate failure, 3 needs review.
if ! make -s -C "${PROJECT_ROOT}" --no-print-directory govulncheck >"${CANDIDATE_JSON}"; then
    echo "candidate govulncheck scan failed" >&2
    exit 2
fi
# The baseline is scanned with its own toolchain, installed from its go.mod,
# so a toolchain-only security update shows up as a fixed vulnerability.
if ! make -s -C "${BASE_DIR}" --no-print-directory govulncheck >"${BASE_JSON}"; then
    echo "baseline govulncheck scan failed" >&2
    exit 2
fi

make -C "${PROJECT_ROOT}" --no-print-directory renovate-security-gate >/dev/null
set +e
"${PROJECT_ROOT}/build/_output/bin/renovate-security-gate" \
    --base "${BASE_JSON}" \
    --candidate "${CANDIDATE_JSON}" \
    --threshold "${THRESHOLD}" \
    --summary "${SUMMARY_FILE}" \
    --result "${RESULT_FILE}"
GATE_STATUS=$?
set -e

case "${GATE_STATUS}" in
    0) result_filter='.sanity_passed == true and .threshold_passed == true and .needs_review == false' ;;
    1) result_filter='(.sanity_passed == false or .threshold_passed == false) and .needs_review == false' ;;
    3) result_filter='.sanity_passed == true and .threshold_passed == false and .needs_review == true' ;;
    *) exit "${GATE_STATUS}" ;;
esac
if ! jq -e '(.sanity_passed | type == "boolean") and
             (.threshold_passed | type == "boolean") and
             (.needs_review | type == "boolean") and
             (.cvss_assessments | type == "array")' "${RESULT_FILE}" >/dev/null ||
   ! jq -e "${result_filter}" "${RESULT_FILE}" >/dev/null; then
    echo "security gate did not produce a valid result for exit status ${GATE_STATUS}" >&2
    exit 2
fi

security_summary=""
if [[ -s "${SUMMARY_FILE}" ]]; then
    security_summary="$(cat "${SUMMARY_FILE}")"
    if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
        printf '%s\n' "${security_summary}" >>"${GITHUB_STEP_SUMMARY}"
    fi
fi

gate_outputs=""
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
    gate_outputs="$(jq -r '
        "needs_review=\(.needs_review)",
        "review_ids=\([.cvss_assessments[] | select(.status == "UNCLEAR") | if .cve != "" then .cve else .osv end] | join(" "))",
        "resolved_ids=\([.cvss_assessments[] | select(.score != null) | (.cve, .osv)] | join(" "))"
    ' "${RESULT_FILE}")"
fi

trap - EXIT INT TERM
cleanup

if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
    {
        if [[ -n "${security_summary}" ]]; then
            echo "security_summary<<SECURITY_SUMMARY_EOF"
            printf '%s\n' "${security_summary}"
            echo "SECURITY_SUMMARY_EOF"
        fi
        printf '%s\n' "${gate_outputs}"
        echo "gate_status=${GATE_STATUS}"
    } >>"${GITHUB_OUTPUT}"
fi

exit "${GATE_STATUS}"
