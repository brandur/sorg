#!/usr/bin/env bash

#
# Prints traffic over the last STATS_HOURS (default 6, at most 24), compared
# to the same hours yesterday and a week ago. It's read straight from
# CloudFront's logs, which arrive within minutes, unlike the daily summaries
# that /stats is built from.
#
# Logs have visitors' IP addresses, so they're downloaded to a temporary
# directory that's deleted on exit. Requires AWS credentials that can read the
# log bucket.
#

set -euo pipefail

hours="${STATS_HOURS:-6}"
logs_region="${STATS_LOGS_REGION:-us-west-2}"
logs_url="${STATS_LOGS_URL:-s3://logs-brandur/brandur.org/}"

# Names of logs start with the ID of the CloudFront distribution they're for.
logs_distribution="${STATS_LOGS_DISTRIBUTION:-E2D97SPIHRBCUA}"

path="${logs_url#s3://}"
bucket_url="https://${path%%/*}.s3.$logs_region.amazonaws.com"
key_prefix="${path#*/}$logs_distribution."

dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
mkdir "$dir/lists" "$dir/logs"

creds="$(aws configure export-credentials --format env-no-export)"
cred() { sed -n "s/^$1=//p" <<< "$creds"; }

# Downloads from S3 in parallel, given curl config lines with each "url" and
# its "output". There are hundreds of small logs, and one curl gets them all
# in a few seconds, where the AWS CLI takes much longer: `aws s3 cp` is a new
# process for each, and `aws s3 sync` lists the whole bucket. Credentials go
# in the config on stdin to keep them out of the process list.
s3_get() {
    {
        printf 'user = "%s:%s"\n' "$(cred AWS_ACCESS_KEY_ID)" "$(cred AWS_SECRET_ACCESS_KEY)"
        if [ -n "$(cred AWS_SESSION_TOKEN)" ]; then
            printf 'header = "x-amz-security-token: %s"\n' "$(cred AWS_SESSION_TOKEN)"
        fi
        cat
    } | curl --config - --aws-sigv4 "aws:amz:$logs_region:s3" --fail --no-progress-meter \
        --parallel --parallel-max 32 --retry 3 --fail-early
}

# Fails unless a directory has as many files as a list has lines, since
# missing logs would show as less traffic, and a parallel curl can succeed
# even though some of its downloads failed.
check_downloaded() {
    local expected actual
    expected="$(wc -l < "$1")"
    actual="$(find "$2" -type f | wc -l)"
    if [ "$expected" -ne "$actual" ]; then
        echo "Only downloaded $((actual)) of $((expected)) files from S3" >&2
        exit 1
    fi
}

now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
go run . stats-now --hours "$hours" --now "$now" --log-hours > "$dir/hours"

while read -r hour; do
    printf 'url = "%s/?list-type=2&prefix=%s"\noutput = "%s"\n' \
        "$bucket_url" "${key_prefix//\//%2F}$hour." "$dir/lists/$hour.xml"
done < "$dir/hours" | s3_get
check_downloaded "$dir/hours" "$dir/lists"

# An hour whose logs haven't started arriving yet has no keys.
{ grep -oh '<Key>[^<]*' "$dir"/lists/*.xml || true; } | sed 's/^<Key>//' > "$dir/keys"
if [ -s "$dir/keys" ]; then
    while read -r key; do
        printf 'url = "%s/%s"\noutput = "%s"\n' "$bucket_url" "$key" "$dir/logs/${key##*/}"
    done < "$dir/keys" | s3_get
    check_downloaded "$dir/keys" "$dir/logs"
fi

go run . stats-now --hours "$hours" --now "$now" --logs-dir "$dir/logs"
