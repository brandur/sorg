# Night Service: picking it up again

Night Service is a third theme for the site, at `/sleeper`: a night train across the Alps, in pixel art. It was made over January 1st, 2027, then shelved that day. It works, but the site is staying with its other two themes for now. It's only on the `night-service` branch, and was never merged or deployed.

This is for whoever continues it, most likely Claude in a new session that remembers none of it. How the theme works is in "Night Service" in `../themes.md`, which is up to date, so read that first. This is the rest: what was asked for, what was turned down, how the art was made, and what's left.

* `original_prompt.md`: the request that started it.
* `mockup.webp`: the picture that came with it. It was "non-binding, inspiration only", and the theme has since moved away from it.
* `image_prompts.md`: every prompt that made the art that's used.

## Starting again

1. Check out `night-service` and merge or rebase on `origin/master`. The branch started from `e5f75593`. Use `origin/master` and not a local `master`, which was behind the first time. See "After a rebase" below.
2. Run `PORT=5081 go run . loop` and open `http://localhost:5081/sleeper`. Restart it after changing Go code. `/stats` is empty without `STATS_DIR` or `make stats-sync`. `/api/warm` is a 404 in development, which is fine.
3. Look at `/sleeper`, `/articles`, `/postgres-queues`, `/fragments/2nd-golden-age`, `/atoms`, and `/stats`, in both modes and on a phone. In zsh, quote addresses that have a `?`.
4. Run `uv run scripts/theme_sleeper_check.py` with `sweep`, `flow`, and `secrets`, then `shots` and look at the pictures. On the computer this was made on, `uv` had no default version in mise, and needed `mise x uv@0.13.15 -- uv run ...`.

### After a rebase

* **Any new page or view** needs a `sleeper_kicker` next to its other kickers, and maybe an entry in the list in `views/_sleeper_head.tmpl.html` for what's at its top.
* **The home page views are separate**, so changes to the content or locals of `views/index.tmpl.html` have to be made in `views/themes/sleeper/index.tmpl.html` too.
* **Renamed pages.** "Human Writing Policy" became "Human" while this was being made, and its kicker had to change to go with it.
* **Changes to the other themes' switching** have to be in all three head scripts, since only one theme is ever on.
* **Contact sheets on `/sequences`**, and the photographer in Dead Letters, were added to master after this branch started. Neither has been looked at with this theme.
* Master also had other themes in progress, in branches of their own. They edit many of the same lines (kickers, the nav, `_themes_head`, the theme list in `build.go`), so expect conflicts there.

## What was asked for, and turned down

In order, since each of these replaced something that had been built. Don't bring the old versions back.

1. **The home page alone**, from the prompt. It went over well.
2. **Its title and nav.** The mockup's winged emblem with a cross, its slanted title, and its speed lines were all disliked. There's no emblem now: the title is upright Federo with a crescent moon for its C. The nav has to be the site's own, in its normal font and position. Upper left is only a small version of the title, without "brandur.org", and the × next to it needs a box that can be seen.
3. **The rest of the site**, as one design language and not decorations on each page.
4. **More sophisticated.** The first version of that was "a little too wonky/cheap". It had yellow and blue signs, orange slabs, and a flat heatmap. The pixel art itself was loved. What fixed it was fewer and quieter colors (ivory, midnight, brass, oxblood), real drawings in place of flat shapes, and an interface made of the same pixels as the art.
5. **No direct links to the other themes.** They're found by easter eggs instead. Linking to the main site is fine.
6. **An egg that can be recognized.** The first one for Sequences & Shutter was a photographer on a hill, 13 pixels tall, and nobody could tell what it was. The lady is as big as the passengers. Anything that matters should be at least that size.
7. **A better top for single pages.** It was a small train on a plain ridge, and didn't look good. Now it's the viaduct, with its river and village.

In short: detail and restraint are liked, and flat, bright, small, or vague things aren't.

## Making art

The art is drawn by Codex's image model, cut out and put on the grid by `scripts/theme_sleeper_art.py`, and never edited by hand. This is `run.sh`, which the prompts use:

```sh
#!/bin/bash
# run.sh name "images" "prompt"
cd "$(dirname "$0")"; n=$1; args=(); for i in $2; do args+=(-i "$i"); done
mkdir -p w_$n
printf '%s' "Use the built-in image_gen tool (imagegen skill) exactly once. Attached image(s) are references for style and palette. After generating, copy the result to $PWD/$n.png. Don't post-process, don't write any code, don't do anything else.

$3" | codex exec --skip-git-repo-check -s workspace-write -C "$PWD" "${args[@]}" - > w_$n/log.txt 2>&1
```

Each takes a minute or so, and several can run at once. Run it in an empty directory, with PNGs of the references in it. Then save the result losslessly in `originals/themes/sleeper/` (`magick x.png -define webp:lossless=true x.webp`), and add it to the art script.

What worked:

* **Attach a picture of the finished cover**, or the nearest existing art, for its style. Words alone drift.
* **Flat magenta (`#ff00ff`)** for everything to be cut out, including window glass. Say that nothing else is magenta.
* **"Strict side elevation, no perspective"**, or things won't line up with the train.
* **Make the night first, then ask for the day as an edit of it**, with everything in the same place. It still moves a little, so the script uses the night's outlines for both where they have to match.
* **Give positions in pixels** for anything that has to line up, like the viaduct's parapet. They're followed roughly, so measure the result.
* **Ask for poses of one person in one image.** Separate images come back at different scales.
* **Ask for no text.** What lettering there is comes from fonts.
* **Fix colors in `grade`** in the script, not with another prompt.

The fonts' originals aren't in the repo. They're Archivo and Federo from Google Fonts, for `scripts/theme_sleeper_fonts.sh`.

## Mistakes to not make twice

* **The bottoms of pages.** The cover's last line once had the same class as the other pages' landscape (`sleeper_foot`), and became a big blue box. It's `sleeper_changes` now.
* **Pixel lettering has real text under it**, which showed through until its color was `transparent !important`.
* **The × was dark on dark**, from the site's rule that inverts icons in dark mode.
* **Mountains behind the nav.** On tablets, a bright summit made the links hard to read. Summits and birds stay below it.
* **Light on the river** was drawn in the arches after the river had been cropped out. `RIVER` and the crop have to agree.
* **The cover's windows** are in three places that have to match, which `TestSleeperScene` checks.

## What's checked, and what isn't

When it was shelved, the Go tests, the linter, and a production build (which also checks for third parties) all passed, as did every command of `theme_sleeper_check.py`, in Chrome on a Mac.

Never tried: Safari, Firefox, real phones, a screen reader, or the live search page's results.

## Undecided

* Whether the top of single pages should be shorter, about 300px where it's now 390. It pushes the writing down.
* The hotel on `/atoms` is swiped sideways on phones. It could be fewer weeks that fit.
* The hotel has snow in light mode too, when everything else is in summer.
* `original_prompt.md` wanted the theme kept off of most of the screen once someone's settled in to read. It mostly is, but the train at the foot of each page is worth another look with that in mind.
* There's only one route, The Postgres Local. The design can take more, and has never been seen with two that cross.
