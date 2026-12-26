#!/usr/bin/env bash
#
# Makes the background of articles' and fragments' social cards from
# internal/socialcard/background_original.jpg, a photo optimized for the web:
# a crop of rocks and surf without the horizon, tinted to match the site's dark
# mode, and darkened behind the title on the left and the minimap at the bottom.
#
# It's only needed to change the background, which is checked in. Changing it
# draws every article's and fragment's card again.

set -euo pipefail

dir="$(dirname "$0")/../internal/socialcard"
photo="$dir/background_original.jpg"
target="$dir/background.jpg"

background="#14151f"
size="1200x630"

# The rotation levels the photo. Values are clamped because some builds of
# ImageMagick let them go past white, which breaks the masks.
"${MAGICK_BIN:-magick}" \
    \( "$photo" -auto-orient -resize 2400x -colorspace gray -colorspace sRGB \
        -virtual-pixel edge -distort SRT -1.03 \
        -crop 2000x1050+200+330 +repage -resize "$size!" \
        -sigmoidal-contrast 3x45% -clamp +level-colors "#0f1018,#d9dce8" \) \
    \( -size "$size" "xc:$background" \
        \( -size "$size" -define gradient:direction=east gradient:white-black \
            -level 30%,100% -clamp -evaluate multiply 0.75 \) \
        -alpha off -compose copyopacity -composite \) \
    -compose over -composite \
    \( -size "$size" "xc:$background" \
        \( -size "$size" -define gradient:direction=south gradient:black-white \
            -level 22%,62% -clamp -evaluate multiply 0.96 \) \
        -alpha off -compose copyopacity -composite \) \
    -compose over -composite \
    -alpha off -strip -sampling-factor 4:4:4 -quality 94 "$target"
