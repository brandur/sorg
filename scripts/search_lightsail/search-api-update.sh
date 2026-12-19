#!/usr/bin/env bash
#
# Deploys the latest search API release, if it's not already running. Runs as
# root every 30 seconds from search-api-update.timer. Installed to
# /usr/local/bin/search-api-update by scripts/search_lightsail_setup.sh.
#
# CI publishes releases with `make search-server-deploy`, which uploads:
#
#     s3://$BUCKET/releases/<version>/sorg-linux-amd64
#     s3://$BUCKET/current     # "<version> <sha256 of the binary>"
#
# This fetches `current`, and if it names a version other than the one
# running, downloads that binary, checks its SHA-256, points
# /opt/search-api/current at it, and restarts the server. If the new version
# fails its health check, it rolls back to the previous one and won't try that
# version again.
#
# /etc/search-api/updater.env (root, 0600) has the bucket, its region, and AWS
# credentials that can only read the bucket. Lightsail instances have no
# instance roles, so a dedicated IAM user's key is the simplest option.
#

set -euo pipefail

# shellcheck source=/dev/null
source /etc/search-api/updater.env
: "${SEARCH_RELEASES_BUCKET:?}" "${SEARCH_RELEASES_REGION:?}"
: "${AWS_ACCESS_KEY_ID:?}" "${AWS_SECRET_ACCESS_KEY:?}"

BASE=/opt/search-api
RELEASES="${BASE}/releases"
FAILED="${BASE}/failed-version"
KEEP_RELEASES=3

# s3_get downloads an S3 object with SigV4-signed curl. The credentials are
# passed in a config on stdin so they never show up in the process list.
s3_get() {
    local key=$1 out=$2
    printf 'user = "%s:%s"\n' "$AWS_ACCESS_KEY_ID" "$AWS_SECRET_ACCESS_KEY" |
        curl --silent --show-error --fail --max-time 120 --retry 2 \
            --aws-sigv4 "aws:amz:${SEARCH_RELEASES_REGION}:s3" --config - \
            --output "$out" \
            "https://${SEARCH_RELEASES_BUCKET}.s3.${SEARCH_RELEASES_REGION}.amazonaws.com/${key}"
}

# healthy checks that the server is up and can reach Turbopuffer with its key,
# by asking it to warm the cache the way the site does. It passes the origin
# secret like CloudFront would.
healthy() {
    local secret
    secret=$(sed -n 's/^SEARCH_ORIGIN_SECRETS=//p' /etc/search-api/env | tr ',' '\n' | tail -n 1)
    for _ in $(seq 1 20); do
        if curl --silent --fail --max-time 5 --output /dev/null http://127.0.0.1:8080/healthz &&
            printf 'header = "X-Origin-Secret: %s"\n' "$secret" |
            curl --silent --fail --max-time 10 --output /dev/null --config - http://127.0.0.1:8080/api/warm; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

s3_get current "${WORK}/current"
read -r version sha256 < "${WORK}/current"
if ! [[ "$version" =~ ^[A-Za-z0-9._-]+$ ]] || ! [[ "$sha256" =~ ^[0-9a-f]{64}$ ]]; then
    echo "Malformed current release pointer; ignoring" >&2
    exit 1
fi

previous=$(readlink "${BASE}/current" 2>/dev/null || true)
if [ "$previous" = "${RELEASES}/${version}" ]; then
    exit 0 # already running
fi
if [ "$(cat "$FAILED" 2>/dev/null)" = "$version" ]; then
    exit 0 # tried and rolled back; wait for the next release
fi

echo "Deploying search API ${version} (was: ${previous:-none})"

if ! echo "${sha256}  ${RELEASES}/${version}/sorg" | sha256sum --check --status 2>/dev/null; then
    s3_get "releases/${version}/sorg-linux-amd64" "${WORK}/sorg"
    if ! echo "${sha256}  ${WORK}/sorg" | sha256sum --check --status; then
        echo "SHA-256 mismatch for ${version}; not deploying" >&2
        exit 1
    fi
    install -d -m 0755 "${RELEASES}/${version}"
    install -m 0755 "${WORK}/sorg" "${RELEASES}/${version}/sorg"
fi

switch_to() {
    ln -sfn "$1" "${BASE}/current.new"
    mv -T "${BASE}/current.new" "${BASE}/current"
    systemctl restart search-api.service
}

switch_to "${RELEASES}/${version}"
if healthy; then
    echo "Deployed search API ${version}"
    rm -f "$FAILED"
else
    echo "Search API ${version} failed its health check" >&2
    echo "$version" > "$FAILED"
    if [ -n "$previous" ]; then
        echo "Rolling back to ${previous}" >&2
        switch_to "$previous"
    fi
    exit 1
fi

# Keep the newest few releases for rollbacks.
find "$RELEASES" -mindepth 1 -maxdepth 1 -type d -printf '%T@ %p\n' | sort -rn |
    tail -n "+$((KEEP_RELEASES + 1))" | cut -d' ' -f2- | xargs -r rm -rf
