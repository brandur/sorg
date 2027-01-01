# Photographs

Photographs that should appear on the home and `/photos`
pages are added manually to Dropbox and into a YAML index,
but then resized and published by the build process.

The process works like this:

1. Make sure that photo is uploaded to Dropbox.
2. Append an entry to `content/photographs/_meta.toml`
   which includes a title, description, and Dropbox share
   URL.
    * It's easy to obtain a share URL by right clicking in
      Finder and selecting "Copy Dropbox Link".
    * Note when copying a Dropbox link, change the `?dl=0`
      at the end to a `?dl=1` ("dl" is "download").
3. Add and commit the entry in Git and push to GitHub.
4. The build process pulls the image down from Dropbox,
   resizes it into a number of sizes, and deploys them with
   the rest of the site.

Nothing else needs committing afterwards.

## Which photos get made

Resized photos aren't stored in Git (they're too big), so a
build needs to know which photos it has to make, and which
have been made already. For each photo, in order:

1. If all of its resized files exist locally, it's done.
2. If production already has them (it's _published_), it
   doesn't need to be made again. `sorg loop` downloads its
   files from brandur.org in the background (see below).
   `sorg build` skips it, because nothing it builds needs
   the files.
3. Otherwise, it's fetched from its original URL and
   resized, which needs ImageMagick.

Whether production has a photo comes from a list of the
photo files it has:

* **In CI**, before building, `make assets-list-published`
  lists the production bucket's `photographs/` into
  `PHOTOS_PUBLISHED_FILE` (and `videos/` into
  `VIDEOS_PUBLISHED_FILE`, see below). That's authoritative,
  so only photos that aren't in it are made, and nothing is
  downloaded. After deploying, `make assets-publish-list`
  uploads a fresh list to
  [brandur.org/photographs/_published.txt][list].

  The development site's build also lists its own bucket
  (`ASSETS_PUBLISHED_EXTRA_BUCKET`), because photos that are
  only on drafts are only there. Like anywhere else, a
  draft's photo needs a new name to be replaced.

* **Elsewhere**, like on a development machine, the build
  fetches that list from production instead. A photo that's
  not in it is checked against production directly, because
  the list may not have caught up yet, like right after a
  `git pull` that brings in a photo that CI just deployed.
  Only a photo that production doesn't have at all is made
  locally, which is normally one you just added.

If production can't be reached, photos that are missing
locally are skipped until a later build.

[list]: https://brandur.org/photographs/_published.txt

## Formats

Photos are resized to the same format as their original,
except that a HEIC is made into a JPEG. A photo's
`override_ext` changes it, like to make a JPEG from a WebP.
Screenshots and images with transparency are better left as
WebPs.

## Metadata

Photos keep their EXIF metadata because it's [occasionally
interesting to people][exif]: camera, lens, exposure, and so
on. That's only about 1 kB. The rest of what cameras add,
often 40 kB or more, is removed after resizing: "maker
notes" (private data in the manufacturer's own format), an
embedded thumbnail, and padding. Serial numbers are too. See
`internal/imageresize/exif.go`.

[exif]: https://brandur.org/fragments/stop-stripping-exif

## AVIF

Each resized JPEG, PNG, or WebP gets an AVIF version next to
it, like `photo@2x.avif`, that looks the same but is about
half the size. It's made from the original, with the same
trimmed EXIF.

A PNG's is about a quarter of its size. It's not lossless,
which would make it bigger than the PNG, but it's higher
quality than a photo's, with color at full resolution, so
that the text in a screenshot stays sharp.

They're extra: whether a photo is finished or published only
depends on its other files, so one without an AVIF isn't
made again. Social cards don't get one, and neither do
photos with a grayscale or CMYK color profile, which Chrome
won't show as an AVIF.

Pages are written with an ordinary `<img>`, and the end of
each build wraps the photos that have an AVIF in a
`<picture>` that offers it (`picture.go`). Browsers without
support for AVIF use the `<img>`. A photo is only wrapped if
all the sizes in its tag have an AVIF, either locally or on
CI's list of published photos, because browsers don't fall
back from a file that turns out to be missing.

The site's own images (`content/images/`) are wrapped too if
there's an AVIF next to them, but the build doesn't make
those. So far, only the Dead Letters theme's art has them.

Feeds and newsletter emails never use AVIF, because many
readers and email clients don't support it.

## Getting photos locally

A fresh checkout has none of the resized photos. `sorg loop`
(run by `make dev`) fills them in: photos that production
has but are missing locally are downloaded from brandur.org
in the background, so the build never waits on them. That
includes photos that arrive later in a `git pull` while the
loop is running. No AWS credentials or ImageMagick are
needed.

* The newest photos in each directory are fetched first. The
  full set is about 1 GB.
* AVIF versions are fetched after everything else, which is
  another 0.5 GB. A page starts using them the next time
  it's rendered, so restart the loop to see them everywhere.
* It can be interrupted at any time. The next `sorg loop`
  fetches whatever's still missing.
* If offline, it retries periodically.
* Set `PHOTO_BACKFILL=false` to turn it off.

`sorg build` never does this.

A photo is remembered as finished once its files are found,
so if they're deleted while `sorg loop` runs, restart it to
have them made or downloaded again.

## Videos

Videos (currently only on atoms) work the same way. They're
fetched from their original URL rather than resized, so they
don't need ImageMagick, and they're stored in
`content/videos` (also not in Git) and served from
`/videos`. CI lists production's videos into
`VIDEOS_PUBLISHED_FILE`, and publishes
[brandur.org/videos/_published.txt][video-list] after
deploying. `sorg loop` downloads missing videos in the
background along with photos, and `PHOTO_BACKFILL=false`
turns off both.

Another kind of downloaded asset can use the same system by
adding an `assetKind` (see `asset_published.go`), a
published list in the Makefile and CI, and a sync in `make
deploy`.

[video-list]: https://brandur.org/videos/_published.txt

## Social cards

Articles, fragments, newsletter issues, and atoms get an
image drawn for them, for when they're shared on Twitter and
the like (see `internal/socialcard`). They're
kept in `content/photographs/cards` and published like
photos, so a build only draws ones that production doesn't
have.

* An article, fragment, or issue gets its title over a photo
  of waves that sinks into a minimap of its text, with code
  in the colors of its highlighting. An atom gets its own words.
* If the piece has an image at the top of its page (`image` or
  `image_url`), that takes the place of the waves, in its own
  colors. Its middle is what shows.
* A `card@2x` image in a piece's `content/images` directory
  goes behind the title instead of either, without appearing
  on the page.
* That image may be a downloaded photo that a build doesn't
  have. The card's name only depends on the photo's name, and
  the card is drawn at the end of the build, from the local
  photo or else a temporary copy of the published one.
* The photo of waves is
  `internal/socialcard/background.jpg`, made by
  `scripts/make_social_card_background.sh` from the whole
  photo in `background_original.jpg`.
* A `twitter@2x` image in a piece's `content/images`
  directory, or an atom's first photo, is used instead of a
  drawn card. Drafts don't get cards.
* A card's name ends in a hash of what it looks like, so
  changing a piece or the design of cards draws new ones at
  new URLs. That gets around Twitter caching images. Old
  cards are left in the bucket.
* The covers of the themes, `/shutter` and `/dead`, have cards
  of their own (see "Social cards" in `docs/themes.md`).
* `sorg loop` doesn't draw them. To see them, run `make
  build`, which draws any that are new.
* One whose title has characters that Cardo doesn't, like
  Japanese, falls back to the site's icon.

## Recovering from a lost bucket

CI won't build if production has no photographs at all,
because it would try to remake every photo from its original
in one run. That would take longer than the job's timeout,
and some old originals may no longer be downloadable.

Instead, copy them back from a development machine, where
`make dev` keeps every photo that the site uses:

``` sh
aws s3 sync content/photographs/ s3://brandur.org/photographs/ \
    --acl public-read --cache-control max-age=2592000 \
    --exclude "*" --include "*.jpg" --include "*.png" --include "*.webp"
```

After that, CI sees them as published and carries on
normally.

If brandur.org can't be reached from a development machine,
photos missing locally are skipped, including a newly added
one, because there's no way to know whether production has
them. To make them locally from their originals anyway,
treat nothing as published:

``` sh
PHOTOS_PUBLISHED_FILE=/dev/null make dev
```

## Marker files

Before published lists, empty `.marker` files committed to
Git tracked which photos were finished. They needed a second
commit after CI had processed each new photo, or the photo
would never be made. They're no longer used, and any left in
`content/photographs` are ignored by Git and the build. To
clear them out:

``` sh
find content/photographs -name '*.marker' -delete
```
