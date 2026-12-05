#!/usr/bin/env bash
# Shared from Baldrick Reserve (shared/go/gh-extension/ready.sh).
set -u

repo_root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel) || exit 1
cd "$repo_root" || exit 1

failed=0
for check in format lint test cc complex meta e2e; do
    printf '\n==> gh flarebyte %s\n' "$check"
    if ! gh flarebyte "$check"; then
        printf 'Failed: gh flarebyte %s\n' "$check" >&2
        failed=1
    fi
done

printf '\n==> Checking branch and main.project.yaml\n'
branch=$(git symbolic-ref --quiet --short HEAD) || branch=
if [[ -z "$branch" || "$branch" == main ]]; then
    printf 'Switch to a feature branch before opening a PR.\n' >&2
    failed=1
fi

main_ref=refs/heads/main
if ! git show-ref --verify --quiet "$main_ref"; then
    main_ref=refs/remotes/origin/main
fi

project_file=main.project.yaml
if [[ ! -f "$project_file" ]] || ! git cat-file -e "$main_ref:$project_file" 2>/dev/null; then
    printf 'Cannot compare %s with %s. Check that both copies exist.\n' "$project_file" "$main_ref" >&2
    failed=1
else
    git diff --quiet --no-ext-diff "$main_ref" -- "$project_file"
    case $? in
        0)
            printf 'Update %s so it differs from main before opening a PR.\n' "$project_file" >&2
            failed=1
            ;;
        1) ;;
        *)
            printf 'Failed to compare %s with %s.\n' "$project_file" "$main_ref" >&2
            failed=1
            ;;
    esac
fi

if [[ "$failed" == 0 ]]; then
    printf '\nPR readiness checks passed.\n'
fi
exit "$failed"
