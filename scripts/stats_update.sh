#!/usr/bin/env bash

#
# Keeps the daily summaries of CloudFront logs that /stats is built from up
# to date. They live in S3, and a local copy is kept in STATS_DIR (default
# ./tmp/stats):
#
#   scripts/stats_update.sh sync       Copies summaries from S3 to STATS_DIR.
#   scripts/stats_update.sh summarize  Syncs, then summarizes the logs for days
#                                      in the last STATS_DAYS (default 7) that
#                                      have no summary yet.
#   scripts/stats_update.sh upload     Uploads new summaries.
#   scripts/stats_update.sh update     Summarizes, then uploads.
#
# Only missing days' logs are downloaded, in one sync. Requires AWS
# credentials that can read the summaries bucket, plus write to it and read
# the log bucket to update.
#

set -euo pipefail

days="${STATS_DAYS:-7}"
logs_dir="${STATS_LOGS_DIR:-./tmp/logs}"
logs_region="${STATS_LOGS_REGION:-us-west-2}"
logs_url="${STATS_LOGS_URL:-s3://logs-brandur/brandur.org/}"
stats_dir="${STATS_DIR:-./tmp/stats}"
stats_url="${STATS_URL:-s3://brandur.org-stats/}"

# Summaries are never rewritten, so only new ones are uploaded.
upload() {
    aws s3 sync "$stats_dir" "$stats_url" --exclude '*' --include '*.json' --size-only --only-show-errors
}

mkdir -p "$stats_dir"

case "${1:-}" in
    sync | summarize | update) ;;
    upload)
        upload
        exit 0
        ;;
    *)
        echo "usage: $0 sync|summarize|upload|update" >&2
        exit 1
        ;;
esac

aws s3 sync "$stats_url" "$stats_dir" --exclude '*' --include '*.json' --only-show-errors

if [ "$1" = "sync" ]; then
    exit 0
fi

includes=()
while read -r pattern; do
    includes+=(--include "$pattern")
done < <(STATS_DIR="$stats_dir" go run . stats-missing --days "$days" --log-patterns)

if [ ${#includes[@]} -eq 0 ]; then
    echo "No days need summarizing"
    exit 0
fi

mkdir -p "$logs_dir"
aws s3 sync "$logs_url" "$logs_dir" --exclude '*' "${includes[@]}" --only-show-errors --region "$logs_region"
STATS_DIR="$stats_dir" go run . stats-summarize --days "$days" --logs-dir "$logs_dir"

if [ "$1" = "update" ]; then
    upload
fi
