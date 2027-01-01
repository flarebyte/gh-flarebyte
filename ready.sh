#!/usr/bin/env bash
# Shared from Baldrick Reserve (shared/go/gh-extension/ready.sh).
set -u

repo_root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel) || exit 1
cd "$repo_root" || exit 1

failed=0
run_check() {
    printf '\n==> %s\n' "$*"
    if ! "$@"; then
        printf 'Failed: %s\n' "$*" >&2
        failed=1
        return 1
    fi
}

for check in format lint build cov cc complex meta e2e version; do
    run_check gh flarebyte "$check"
done
if [[ -d doc && -n $(find doc -type f \( -name '*.flyb.cue' -o -name '*.seer.cue' \) -print -quit) ]]; then
    if [[ ! -f doc/design-meta/app.flyb.cue ]] ||
        run_check flyb lint documents --config doc/design-meta/app.flyb.cue; then
        run_check gh flarebyte doc
    fi
fi
run_check gh flarebyte repo audit
run_check gh arrow sync check
run_check gh dependency-pulse list go --check
if [[ -f .gh-directory-canopy.cue ]]; then
    run_check gh directory-canopy run --all
fi

printf '\n==> Checking branch\n'
branch=$(git symbolic-ref --quiet --short HEAD) || branch=
if [[ -z "$branch" || "$branch" == main ]]; then
    printf 'Switch to a feature branch before opening a PR.\n' >&2
    failed=1
fi

if [[ "$failed" == 0 ]]; then
    status=PASS
    color=$'\033[32m'
    status_fd=1
else
    status=FAIL
    color=$'\033[31m'
    status_fd=2
fi

if [[ -t "$status_fd" && -z "${NO_COLOR:-}" && -n "${TERM:-}" && "$TERM" != dumb ]]; then
    status="${color}${status}"$'\033[0m'
fi
printf '\nPR readiness %s\n' "$status" >&"$status_fd"
exit "$failed"
