# Objects in Sequences & Shutter

Each section of the site has an object at its top in the Sequences & Shutter theme: a press for articles, a typewriter for atoms, and so on. This is how they were decided on, and how to make another that looks like part of the set. See "Sequences & Shutter" in `themes.md` for the theme itself, and "Remaking the art" there for running the script.

| Page | Object | Why |
| --- | --- | --- |
| `/articles` | `rotary-press` | The press room |
| `/atoms`, `/twitter` | `teletype` | The wire desk |
| `/fragments` | `notebook` | The reporter's notebook |
| `/newsletter` and back issues | `carrier-pigeon` | Circulation |
| `/sequences`, `/photos` | `filmstrip` | The darkroom and the print archive |
| `/stats` | `mainframe` | The counting house |
| `/now` | `airliner` | The foreign desk |
| `/uses` | `atomic-laptop` | Marvels of tomorrow |
| `/about` | `microphone` | The masthead: whose voice this is |
| `/john-muir-trail` | `john-muir-trail` | The Sierra crest |

Pages with none get the lady. She and the gentleman are drawings, made in another way, and nothing here applies to them. Don't change them while working on objects.

## What makes them work

An object should be big and dramatic, and still be part of the page's dots, and not a picture on top of them.

* **Photographs, not drawings.** They're black and white, as if from a picture magazine of about 1955, so their shapes come from light and not from outlines.
* **Big.** They're 700 to 1060 wide on art that's 1200 wide. They go on under the nav, off the page, and behind photos, and it's fine that parts are covered.
* **A bold silhouette that sweeps.** A loop of paper, a twist of film, a plane crossing a globe. They're seen from close and a little below, so that they loom.
* **On the field's own grid of dots**, exactly between its dots (`print_thing` in `scripts/theme_shutter_art.py`), so that the two are one screen in two inks.
* **The field is in their shadows.** Its red shows through what's dark, and is hidden by what's light (`THING_COVER`).
* **They thin out** toward the text (`THING_REACH`), under the nav (`THING_NAV`), at their outlines (`THING_EDGE`), and lower down.
* **Never a negative.** In light mode their shadows are printed in ink, and in dark mode their lights are printed in paper.
* **At most a little red**, on one part: the hubs of the reels, a pencil, one key.

## What was tried and didn't

* **Drawings with hard outlines**, which were the first ones. They looked like cartoons. Blurring them made them smudges, and fading them didn't help.
* **Dots of a different size from the field's.** Even 6.8 against the field's 6.5 beats, and looks like one picture laid over another.
* **Dark mode from a drawing's pale parts.** It was mostly their trim, which made thick glowing outlines.
* **Composing them wide and low to be seen whole** above a page's content. They looked small and tidy in a corner, and the cartoons they replaced were better. All of them were remade with the cartoons' compositions, which is when it all worked.
* **Full strength under the nav.** The globe made its links hard to read.
* **For `/about`**, where a photo covers all but the top of it, so that the object's top edge has to be enough:
    * A reporter's fedora with a press card, which was easy to read but a cliché, and slight next to the others.
    * A press camera with a flash, and a fountain pen's nib, whose best parts were behind the photo.
    * A wood-type ampersand for the masthead, which was only curls when cropped.
    * A lens with its shutter's blades half closed, for the theme's name, which looked like a clock.
    * A telephone, which was good, and the runner-up.
    * The lady, who was there before, cut off at the mouth.

## Choosing a subject

* Start from the page's kicker ("Plate VI · The counting house"), which is a department of an imaginary magazine. What's in that room? It should be from about 1955, like something a picture magazine's staff would use or photograph. Anything modern is imagined as 1955 would have built it, like the computer.
* See how much of it will show. Take a screenshot of the page at 1440px wide first. Most have about 260px under the nav before they're covered, but `/about` only has about 120, and a strip down the right. What makes the object recognizable has to be there.
* No people, and nothing that's already on another page.
* Avoid props that stand for a job, like the fedora. A machine or a tool is better, and so is something with a pattern that dots can make bold, like a grille, spokes, or sprocket holes.
* If it's not obvious, make three or four, and look at each of them on the page. They look very different there than by themselves.

## Making one

They're made with Codex's image tool. Put this in a prompt, with the description at the end, and attach one from the set (`mainframe.webp` is a good one, as a PNG) so that the finish matches:

> Use your built-in image_gen tool exactly once to make a NEW image (if the call errors, fix it and retry), at the highest quality and largest resolution available. Then copy the resulting PNG, unmodified, to ./NAME.png in the current directory. Do nothing else: no other files, no post-processing, no scripts. Transparency must be real alpha from the tool.
>
> The attached image is from the same set. Match its photographic style, lighting, contrast, and finish exactly, but not its subject.
>
> STYLE: a dramatic real black-and-white photograph from about 1955, as on the cover of a great picture magazine: large-format camera, close to the subject and slightly below it so that it looms, silver gelatin print, one hard raking key light from the upper left with a soft fill, rich deep shadows, brilliant highlights, a long range of grays, believable materials and wear, correct engineering. Photographic, NOT an illustration: no outlines, no drawn linework, no cel shading, nothing cute. Monumental and elegant. It will be printed as a coarse halftone, so bold simple masses with strong contrast between neighboring planes, and not much tiny detail. Entirely neutral grayscale apart from any red named below, which is a muted vermilion. No legible text, no logos, no people.
>
> FRAMING: the subject is large and fills the frame, facing or leading toward the LEFT, wholly inside it with a small margin. Genuinely TRANSPARENT background: no backdrop, no floor, no cast shadow on the ground.
>
> IMAGE:

And run it, which takes a minute or two. Several can run at once:

    codex exec --skip-git-repo-check -s workspace-write -c model_reasoning_effort='"low"' -i mainframe.png - < prompt.txt

The microphone's description, as an example of how much to say:

> square. A 1950s broadcasting microphone of the big streamlined chromed kind, like a Shure Unidyne 55, colossal and close, three-quarter view facing left, seen from slightly below so that it looms: its ribbed grille of bold vertical chrome bars over dark cloth fills the upper two thirds of the frame, brilliant highlights down the left edges and black between the bars, on a swivel yoke and a stout stand that runs out of the bottom with a cloth-covered cable curling away to the right. One small red element: a strip of red cloth showing behind the central bars.

What helps in a description:

* The shape of the frame, the angle, and what should be highest and brightest.
* What the drama is, in a sentence: "the bright ribbon of paper against the black machine".
* Real models to go by: a Lockheed Constellation, a Speed Graphic, an Olivetti.
* What it mustn't turn into: "not a toy", "must not look like a television".
* To remake something whose composition is already good, attach it, and say that it's a reference for the subject, pose, and composition only, and that its style is wrong. That's how all but the microphone were made, from the old drawings.
* Make two of each and pick one. Look for wings that are cut off at the edge, and straight cuts.

What to ask Claude for, to get all of this: "Make a Sequences & Shutter object for `/<page>`, following `docs/shutter_objects.md`. Try a few ideas and show me them on the page."

## Adding it

1. Save it as `originals/themes/shutter/<name>.webp` (`magick drawing.png -quality 95 <name>.webp`).
2. Add it to `THINGS` in the script, starting around 700 wide and with `left` a little less than that, so that it goes just off the right of the page. Its `top` is from -30 to -110. Only its thin left end should be under the introduction. `gamma` over 1 darkens something that's mostly white, like the notebook, which is otherwise a pale slab in dark mode.
3. Print it, which takes under a minute: `uv run scripts/theme_shutter_art.py <name>`.
4. Put `{{- define "shutter_art" -}}<name>{{- end -}}` at the top of the page's template, and add its four rules to `theme_shutter.css`, next to the others. Change the count in `TestShutterArt`.
5. Dead Letters uses the same name to pick its own art, and `TestDeadArt` fails without it. Make it some (see `dead_letters_art.md`), or put `{{- define "dead_page_art" -}}astrid{{- end -}}` in the template to have Astrid there, like `/about`.
6. Look at it in light and dark mode at 390, 800, 1024, 1440, and 1920px wide. Check the nav's links and the introduction over it, and hard reload, since browsers hold on to old art.
