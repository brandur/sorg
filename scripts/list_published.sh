#!/usr/bin/env bash
#
# Lists the files that production already has under one asset directory (like
# `photographs` or `videos`) into a file, one per line relative to that
# directory, so that a build skips them. Leftover marker files and the
# published list itself aren't assets. See docs/photographs.md.
#
# Usage:
#
#     scripts/list_published.sh BUCKET DIR OUTPUT_FILE [--require-nonempty]
#
# With `--require-nonempty`, fails if production has nothing in the directory,
# which probably means its bucket was lost. Rather than having a build remake
# everything from originals, it should be restored first.
#

set -euo pipefail

if [[ $# -lt 3 ]]; then
    echo "usage: $0 BUCKET DIR OUTPUT_FILE [--require-nonempty]" >&2
    exit 1
fi

bucket="$1"
dir="$2"
output="$3"
require_nonempty="${4:-}"

published_list="_published.txt"

aws s3api list-objects-v2 --bucket "$bucket" --prefix "$dir/" --query 'Contents[].Key' --output json > "$output.json"

# The query produces `null` when nothing matches the prefix.
if [[ "$(tr -d '[:space:]' < "$output.json")" == "null" ]]; then
    echo "[]" > "$output.json"
fi

if [[ "$require_nonempty" == "--require-nonempty" ]] && [[ "$(tr -d '[:space:]' < "$output.json")" == "[]" ]]; then
    echo "Production has nothing in $dir/. If its bucket was lost, restore it first rather than having a build remake everything. See docs/photographs.md." >&2
    rm "$output.json"
    exit 1
fi

jq -r --arg prefix "$dir/" '.[] | ltrimstr($prefix)' "$output.json" > "$output.all"

# grep exits 1 when it selects nothing, which is fine here.
{ grep -v -e '\.marker$' -e "^${published_list//./\\.}\$" "$output.all" || true; } | sort > "$output"

rm "$output.json" "$output.all"
wc -l "$output"
