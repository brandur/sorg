#!/bin/bash
#
# Cuts down the Night Service theme's fonts to Latin letters and the weights
# that it uses. Takes a directory with the originals from Google Fonts:
# Archivo[wdth,wght].ttf, Archivo-Italic[wdth,wght].ttf, and Federo-Regular.ttf,
# which the title and headings are made from.
#
#     scripts/theme_sleeper_fonts.sh ~/Downloads/fonts

set -euo pipefail

from="$1"
to="$(dirname "$0")/../content/fonts"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

unicodes="U+20-7E,U+A0-FF,U+131,U+152-153,U+2013-2014,U+2018-201A,U+201C-201E,U+2020-2022,U+2026,U+2190-2193"

fonttools() {
    uvx --from 'fonttools[woff]' "$@"
}

fonttools fonttools varLib.instancer -q "$from/Archivo[wdth,wght].ttf" wdth=100 wght=400:700 -o "$work/latin.ttf"
fonttools fonttools varLib.instancer -q "$from/Archivo-Italic[wdth,wght].ttf" wdth=100 wght=400:700 -o "$work/latin-italic.ttf"
fonttools python "$(dirname "$0")/theme_sleeper_title.py" "$from/Federo-Regular.ttf" "$work/title.ttf" "$work/headings.ttf"

fonttools pyftsubset "$work/latin.ttf" --unicodes="$unicodes" --flavor=woff2 --output-file="$to/archivo/latin.woff2"
fonttools pyftsubset "$work/latin-italic.ttf" --unicodes="$unicodes" --flavor=woff2 --output-file="$to/archivo/latin-italic.woff2"
fonttools pyftsubset "$work/headings.ttf" --unicodes="$unicodes,U+101,U+113,U+14D,U+16B" --flavor=woff2 --output-file="$to/night_service/headings.woff2"
fonttools pyftsubset "$work/title.ttf" --text="NIGHT SERVICE" --flavor=woff2 --output-file="$to/night_service/title.woff2"
