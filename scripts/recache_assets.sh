#!/usr/bin/env bash

#
# Sets the Cache-Control of fonts, images, photographs, and videos that are
# already in S3 by copying each object onto itself. `make deploy` skips files
# that are already there, so a change to their cache times otherwise only
# applies to new ones. Run it with `make assets-recache`, which provides the
# cache times.
#
# Usage:
#
#     FONTS_CACHE=... IMAGES_CACHE=... PHOTOS_CACHE=... \
#         scripts/recache_assets.sh BUCKET [AWS_CLI_FLAGS...]
#
# Pass --dryrun to only print the copies. It's safe to run more than once.
#
# Replacing an object's metadata drops all of it, along with its ACL, so each
# copy sets the content type for its extension and makes it public again.
# Nothing else is set on these objects by `make deploy`. Files with other
# extensions aren't copied, which leaves out `_published.txt` (cached for a
# minute) and old marker files. Neither are CSS and JavaScript, which get a new
# URL, and so a new object, whenever they change.
#

set -euo pipefail

if [[ $# -lt 1 ]]; then
    echo "usage: $0 BUCKET [AWS_CLI_FLAGS...]" >&2
    exit 1
fi

bucket="$1"
shift

: "${FONTS_CACHE:?is required}" "${IMAGES_CACHE:?is required}" "${PHOTOS_CACHE:?is required}"

# recache DIR CACHE_CONTROL EXTENSION=CONTENT_TYPE...
recache() {
    local dir="$1" cache="$2" type
    shift 2

    for type in "$@"; do
        echo "=== $dir/*.${type%%=*}: $cache"
        aws s3 cp "s3://$bucket/$dir/" "s3://$bucket/$dir/" --recursive \
            --exclude '*' --include "*.${type%%=*}" \
            --metadata-directive REPLACE --acl public-read \
            --cache-control "$cache" --content-type "${type#*=}" \
            "${flags[@]+"${flags[@]}"}"
    done
}

flags=("$@")
images=(avif=image/avif jpg=image/jpeg png=image/png svg=image/svg+xml webp=image/webp)
videos=(mp4=video/mp4 webm=video/webm)

recache assets/fonts "$FONTS_CACHE" ttf=font/ttf woff2=font/woff2

# The site no longer uses /assets/passages or /assets/twitter-cards, but links
# to them from elsewhere, like old emails, still do.
recache assets/images "$IMAGES_CACHE" "${images[@]}" "${videos[@]}"
recache assets/passages "$IMAGES_CACHE" jpg=image/jpeg
recache assets/twitter-cards "$IMAGES_CACHE" png=image/png

recache photographs "$PHOTOS_CACHE" "${images[@]}"
recache videos "$PHOTOS_CACHE" "${videos[@]}"
