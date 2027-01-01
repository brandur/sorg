#!/usr/bin/env bash
#
# Waits for other jobs in the same GitHub Actions run to succeed, and fails as
# soon as one of them doesn't. It's like a job's `needs`, except that the job
# can do some of its work (like building the site) while it waits, rather than
# only starting afterwards.
#
# Usage:
#
#     scripts/wait_for_jobs.sh JOB...
#
# Needs GH_TOKEN with permission to read Actions. WAIT_TIMEOUT is how many
# seconds to wait for (default 900).
#

set -euo pipefail

if [[ $# -eq 0 ]]; then
    echo "usage: $0 JOB..." >&2
    exit 1
fi

timeout="${WAIT_TIMEOUT:-900}"
url="repos/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID/jobs?filter=latest&per_page=100"

while true; do
    # An API error isn't a job failing, so try again until the timeout.
    if jobs="$(gh api "$url" --jq '.jobs[] | "\(.name) \(.conclusion // "pending")"')"; then
        waiting=()
        for job in "$@"; do
            # A job that isn't listed yet is still waited for.
            conclusion="$(awk -v job="$job" '$1 == job { print $2 }' <<< "$jobs")"
            case "$conclusion" in
                success) ;;
                "" | pending) waiting+=("$job") ;;
                *)
                    echo "$job didn't succeed: $conclusion" >&2
                    exit 1
                    ;;
            esac
        done

        if [[ ${#waiting[@]} -eq 0 ]]; then
            echo "All succeeded: $*"
            exit 0
        fi
        echo "Waiting for: ${waiting[*]}"
    fi

    if (( SECONDS >= timeout )); then
        echo "Gave up after $timeout seconds" >&2
        exit 1
    fi
    sleep 2
done
