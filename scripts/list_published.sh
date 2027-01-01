#!/usr/bin/env bash
#
# Lists the files that production already has under one asset directory (like
# `photographs` or `videos`) into a file, one per line relative to that
# directory, so that a build skips them. Leftover marker files and the
# published list itself aren't assets. See docs/photographs.md.
#
# Usage:
#
#     scripts/list_published.sh BUCKET DIR OUTPUT_FILE --require-nonempty|--allow-empty [EXTRA_BUCKET]
#
# With `--require-nonempty`, fails if production has nothing in the directory,
# which probably means its bucket was lost. Rather than having a build remake
# everything from originals, it should be restored first.
#
# With EXTRA_BUCKET, files that are in either bucket are listed.
#

set -euo pipefail

if [[ $# -lt 4 ]] || [[ "$4" != "--require-nonempty" && "$4" != "--allow-empty" ]]; then
    echo "usage: $0 BUCKET DIR OUTPUT_FILE --require-nonempty|--allow-empty [EXTRA_BUCKET]" >&2
    exit 1
fi

bucket="$1"
dir="$2"
output="$3"
empty="$4"
extra_bucket="${5:-}"

published_list="_published.txt"

# Lists a bucket's files into $output.BUCKET.
list() {
    aws s3api list-objects-v2 --bucket "$1" --prefix "$dir/" --query 'Contents[].Key' --output json > "$output.$1.json"

    # The query produces `null` when nothing matches the prefix. grep exits 1
    # when it selects nothing, which is fine here.
    jq -r --arg prefix "$dir/" '. // [] | .[] | ltrimstr($prefix)' "$output.$1.json" > "$output.$1.all"
    { grep -v -e '\.marker$' -e "^${published_list//./\\.}\$" "$output.$1.all" || true; } > "$output.$1"
    rm "$output.$1.json" "$output.$1.all"
}

lists=("$output.$bucket")
if [[ -n "$extra_bucket" ]]; then
    lists+=("$output.$extra_bucket")
    list "$extra_bucket" &
    extra_pid=$!
fi
list "$bucket"
if [[ -n "$extra_bucket" ]]; then
    wait "$extra_pid"
fi

if [[ "$empty" == "--require-nonempty" ]] && [[ ! -s "$output.$bucket" ]]; then
    echo "Production has nothing in $dir/. If its bucket was lost, restore it first rather than having a build remake everything. See docs/photographs.md." >&2
    rm "${lists[@]}"
    exit 1
fi

sort -u "${lists[@]}" > "$output"
rm "${lists[@]}"
wc -l "$output"
