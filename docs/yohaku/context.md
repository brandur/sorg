# Yohaku: picking it up again

Yohaku (余白) is an ultra-minimal theme for the site, at `/yohaku`. It was made over January 1st, 2027. It covers the whole site and works, and it was going well when it was set aside to work on other themes and to move to another computer. It's only on the `yohaku` branch, and hasn't been merged or deployed.

This is for whoever continues it, most likely Claude in a new session that remembers none of it. How the theme works, and its rules, are in "Yohaku" in `../themes.md` and at the top of `content/stylesheets/theme_yohaku.css`, which are up to date, so read those first. This is the rest: what was asked for, what was turned down, and what's left.

## Starting again

1. Check out `yohaku` and merge or rebase on `origin/master`. The branch started from `24c91ac7`. See "After a rebase" below.
2. Run `PORT=5077 go run . loop` and open `http://localhost:5077/yohaku`. Restart it after changing Go code. `/stats` is empty without `STATS_DIR` or `make stats-sync`. Searching needs the API that `make dev` runs.
3. Look at `/yohaku`, `/articles`, `/idempotency-keys` (the longest table of contents), `/fragments/rails-world-2024` (a photo at the top), `/atoms`, `/search`, and `/stats`, in both modes and on a phone. In zsh, quote addresses that have a `?`.
4. Run `uv run scripts/theme_yohaku_check.py` with `sweep`, `flow`, and `contrast`, then `shots` and look at the pictures. On the computer this was made on, `uv` had no default version in mise, and needed `mise x uv@0.13.15 -- uv run ...`.

### After a rebase

* **`AGENTS.md` conflicts with master**, in its section on themes. As of `4c40a0c0`, nothing else does.
* **Night Service (`night-service`) edits many of the same lines**, since it's a theme too: the nav, `_themes_head`, `build.go`, kickers in `views/*/show.tmpl.html`, and tests. Whichever is merged second has conflicts there. Its script and this one also have to turn each other off, since only one theme is ever on. There would then be five home page views to keep the same.
* **Any new page or view** needs a `_yohaku_kicker` if it's a single piece, or a `_yohaku_kanji` in its title if it's a section.
* **Contact sheets on `/sequences`**, and "A section on writing" and the work history on `/about`, were added or changed on master after this branch started. None of them has been looked at with this theme.
* **The home page views are separate**, so changes to the content or locals of `views/index.tmpl.html` may have to be made in `views/themes/yohaku/index.tmpl.html` too.

## What was asked for, and turned down

The request was for the strongest possible case for ultra-minimalism, with a Japanese accent: inspired by it, rather than a copy of or homage to anything in particular, so nothing on the site or in the repo credits a source. It's a bit of a joke, but it has to be completely usable. What was said about each version, in order, so that the old ones aren't brought back:

1. **Practical before pure.** The first home page had an empty half that filled with a summary when an entry was pointed at, and entries that got paler with age. It "feels weird to use". Nothing depends on hovering now.
2. **The nav has to have what the other themes' do,** in the same places: the theme's name in the upper left with an × next to it, and the light and dark toggle in the upper right, with an outline. Its circles for icons were liked.
3. **Titles have to be distinct from their summaries.** With one weight, that's from space and the two inks.
4. **Japanese, tastefully,** and only for names.
5. **The name.** It was "White" at first. Yohaku was picked over Margin, Frost, Blank, and Ma.
6. **"Bylines & Corrections"** is a magazine's, so here it's 奥付 Colophon.
7. **Side column text was hard to select,** and the table of contents was hard to read and to select. Both took work to fix, so test selecting by dragging with a mouse after changing them.
8. **The atoms heatmap was too intense,** then too dense, and needed feedback when a day is pointed at. Days without atoms are blank, and dots grow with the number of atoms.
9. **Bubbles around search's examples** were too intense, and the text wasn't centered in them. They're underlined words.

### The inks

These went back and forth, so change them carefully. Contrast is against the paper, in light mode and then dark:

| Version | Paler ink | What was said |
| --- | --- | --- |
| Regular weight | 5.8, 6.1 | Contrast is low, especially the nav, partly because the typeface is so light |
| Medium weight | 7.7, 8.1 | Great, but hard to tell from the darker ink |
| Medium, darker ink darkened, and the nav in it | 5.0, 5.3 | "A little too gray now" |
| The same, with the paler ink in between | 6.4, 6.6 | "Very good", and the prose is very readable, but slightly overcompensated. Could it be a little more minimal? |
| **Now:** the nav in the paler ink, no boxes around the × or the chosen mode, more space, fainter underlines | 6.4, 6.6 | Not commented on yet |

The last step left the typeface and both inks as they were, because how the prose reads is what was liked most.

## Mistakes to not make twice

* **What overrides the theme.** Tailwind's utilities are in a cascade layer, so anything in the theme's stylesheet beats them. `tailwind_custom.css`, `syntax.css`, and `<style>`s in pages aren't, and are loaded after it, so overriding those takes `:root.theme_yohaku` or `!important`.
* **Small dots drawn as boxes** are rounded to whole pixels and look squashed. The heatmap's are gradients.
* **Shippori Mincho sits low on its line,** so what's centered next to it, or has an outline around it, is nudged by a pixel or two.
* **Its font is only a few hundred characters.** Anything in Japanese that isn't in `scripts/theme_yohaku_font.py` is in another font. A test checks.
* **The nav barely fits on one line at 1280 pixels** wide. Wider letters or gaps make "Search" crowd the toggle.
* **The heatmap's tooltip** ran off the right edge in every theme. It's now kept inside the grid, in `views/atoms/index.tmpl.html`, which is the one fix here that changes the rest of the site.

## What's checked, and what isn't

When it was set aside, the Go tests, the linter, and a production build (which also checks for third parties) all passed, as did every command of `theme_yohaku_check.py`, in Chrome on a Mac.

Never tried: Safari, which draws text differently, Firefox, Windows, real phones, or a screen reader.

## Undecided

* Whether the last step is minimal enough. The next thing to take out would be the summaries on the home page, leaving dates and titles. It'd be much emptier, but harder to tell what anything is about.
* **The Japanese should be read by someone who knows it** before this is published. 連作 for sequences is the least certain: it's a series of works by one artist, but also planting the same crop year after year.
* The home page has only the first two sentences of the usual introduction. The rest links to pages that are in the nav.
