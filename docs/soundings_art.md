# Art for Soundings

How to draw more sea creatures (and things from the boat) for the [Soundings theme](themes.md#soundings) that look like they're from the same book as the others. What the finished art is used for, and where everyone is, is in "Soundings" in `docs/themes.md`.

They're drawn by an image model, through Codex's command line, which has one built in. What makes them match is mostly three things, in order of how much they matter:

1. **Attaching two drawings that we already have**, and asking for a match.
2. **The same style paragraph every time**, word for word.
3. **Asking for one thing at a time, alone, on transparency.** The page puts them together, so that they can move and be any size.

## Drawing one

Work in a directory outside of the repository's tracked files. `tmp/` is ignored.

```sh
mkdir -p tmp/soundings-art && cd tmp/soundings-art

# Codex needs PNGs to look at.
for name in cuttlefish manta; do
    magick ../../originals/themes/soundings/$name.webp -resize 1400x1400 $name.png
done

cat > style.txt <<'EOF'
STYLE: a lavish 1960s oceanographic expedition book plate. Precise, confident linework of a natural history engraving, graphic shapes of a Japanese woodblock print, saturated gouache color on slightly grainy paper, sunkissed and vintage: vermilion, burnt orange, apricot, cream, ochre and teal shadows. Match the rendering style, palette and level of detail of the attached reference drawings exactly, as if from the same book, but make an original drawing. One animal only, whole, nothing cropped, on a genuinely transparent background. No water, bubbles, plants, rocks, shadow or ground. Absolutely no text, labels, borders or signatures. Not a cartoon, not a photo, not a 3D render, not clip art.
EOF

cat > seadragon.txt <<'EOF'
IMAGE: a leafy seadragon (Phycodurus eques) in side view, facing left, landscape framing. Long tubular snout, arched neck, curved ridged body of bony rings, tail trailing down and to the right in a loose curl, and its full extravagance of branching leaf-like appendages streaming back in the current. Golden ochre and apricot body with cream bands, leaves going from amber to vermilion at the tips with teal veins. Ornate, elegant, baroque silhouette.
EOF

name=seadragon
codex exec --skip-git-repo-check -s workspace-write -c model_reasoning_effort='"low"' \
    -i cuttlefish.png -i manta.png -- "Use your built-in image_gen tool exactly once to make one image, at the highest quality and largest resolution available. Then copy the resulting PNG, unmodified, to ./$name.png in the current directory. Do nothing else: no other files, no post-processing, no scripts. Transparency must be real alpha.

$(cat $name.txt)

$(cat style.txt)" < /dev/null
```

That takes a minute or so. They can run at the same time, so for anything that matters, draw three and pick one. Without `< /dev/null`, Codex waits for more of a prompt.

## Describing it

Only the `IMAGE:` paragraph changes. Those that worked have these, in about this order:

* **Its name and its scientific name.** The second gets the right species instead of a generic fish.
* **The view and which way it faces.** Side view or three-quarters, and **facing left**, toward the writing, since art's on the right of the page. (What's at the bottom of the dive faces right.)
* **The framing:** landscape for nearly everything, which is the shape of the space beside a title.
* **Its anatomy, part by part.** Without it, models leave out fins, or add them. Say what's odd about it: "a scalloped clavus instead of a tail".
* **Its colors, by name, from the palette** (below), even if that's not quite what it looks like in life.
* **One line of character,** which does more than it seems like it should: "haughty expression", "absurd and dignified at once", "like the beast an expedition spent years looking for". Keep it about bearing. It should never have a human face.

More that were used:

> **Lionfish:** a red lionfish (Pterois volitans) in three-quarter side view, facing left, landscape framing, fins fully flared like a theatrical fan: long separate dorsal spines like banners, wide feathery pectoral fins spread open below and behind. Bold vermilion and cream stripes, fine maroon linework, translucent apricot spotted tail fins, small tentacles over the eye, haughty expression.

> **Zebra shark:** a zebra shark (Stegostoma tigrinum) swimming, in side view from very slightly above, facing left, wide landscape framing. Correct anatomy: blunt rounded head with small barbels, ridges running along the body, five gill slits, small dorsal fins set far back, broad pectoral fins, and a single very long ribbon-like tail as long as the body, in a graceful S-curve. Warm cream and golden ochre skin covered in bold dark navy-brown leopard spots, turning to rings and bars toward the tail, with vermilion shadows. Majestic, slightly mythical, like the beast an expedition spent years looking for.

> **Ocean sunfish:** a giant ocean sunfish (Mola mola) in pure side view, facing left. Correct anatomy: an enormous tall oval disc of a body that looks cut off behind, tall pointed dorsal and anal fins straight up and down, scalloped clavus instead of a tail, tiny pectoral fin, small round surprised mouth, big mild eye. Skin patterned in swirling woodblock-like marbling of cream, apricot and dusty teal with vermilion edges on the fins. Absurd and dignified at once.

> **Spanish dancer:** a Spanish dancer nudibranch (Hexabranchus sanguineus) swimming in open water, landscape framing, travelling to the left, its wide mantle unfurled in big rippling ruffles like a flamenco skirt mid-turn. Brilliant vermilion and crimson with a cream and apricot frilled margin, fine engraved contour lines following every fold, two small horn-like rhinophores at the head on the left and a feathery rosette of gills on its back. Sumptuous, full of movement.

> **Blanket octopus:** a female blanket octopus (Tremoctopus violaceus) gliding through open water, side view, travelling to the left, landscape framing. Small smooth head with a large, calm eye with a horizontal slit pupil, and between her long upper arms an enormous billowing cape of webbing streaming out behind her to the right like a silk opera cloak in the wind, with rippling, fringed edges and rows of round spots like peacock feathers. Cape in crimson, magenta and deep violet fading to apricot at its hem, silver-blue head. Every fold followed by fine engraved contour lines. Theatrical, regal, unhurried.

> **Oarfish:** a giant oarfish (Regalecus glesne), side view, head at the left, very wide landscape framing. An immensely long, thin, ribbon-like silver body in two slow, elegant S-curves receding to the right, with faint blue-gray squiggles and dashes along it. A vivid vermilion dorsal fin runs the whole length, rising over the head into a tall crest of long separate crimson plumes, and two single long thread-like red pelvic fins trail below, each ending in a small oar-shaped tip. Blunt face with a small protruding mouth and a large round eye with a round black pupil. The sea serpent of sailors' stories, serene and ancient.

> **Paper nautilus:** a paper nautilus (Argonauta argo), which is a small octopus living in her own delicate shell, side view, drifting to the left, landscape framing. The shell is paper-thin, translucent ivory, flattened and spiral, with fine radiating ribs and two rows of small dark knobs along its keel, warm light glowing through it. The octopus leans out of its opening: silvery-rose skin with fine speckles, a large bright eye with a horizontal slit pupil, slender curling arms with tiny suckers, and two broad silver web-arms wrapped back over the outside of the shell like hands holding a treasure. Apricot, rose, ivory and teal shadows. Exquisite, precious, a little shy.

> **Thresher shark:** a pelagic thresher shark (Alopias pelagicus), side view, swimming to the left and turning slightly, very wide landscape framing. Sleek, torpedo-shaped body, short conical snout, very large round dark eye, small mouth, long straight pectoral fins, five short gill slits, and a scythe-like tail whose upper lobe is as long as its whole body, sweeping back and up in one immense, graceful arc. Deep indigo and slate blue back with violet sheen, warm silver and cream flank and belly, a thin vermilion and apricot rim of low sun along its back and the edge of its tail. Fine engraved lines following the body. Shy, aristocratic, impossibly elegant.

> **Dumbo octopus:** a dumbo octopus (Grimpoteuthis), three-quarter side view, hovering and drifting to the left, landscape framing. A soft, rounded, bell-like body with two big ear-like fins flapping out at the sides of its head, a large dark glossy round eye, and short arms joined almost to their tips by a wide webbed skirt that is billowing open like a parasol, with a row of small suckers and fine hairs inside. Pale rose, apricot and ivory skin with violet and teal shadows, dimly lit, as if by a submarine's lamp. Fine stippled engraving. Tender, curious, otherworldly, and naturalistic: an animal and not a cartoon, with no smile and no human expression.

> **Coelacanth:** a coelacanth (Latimeria chalumnae), side view, facing left, landscape framing. A big, heavy, armored fish unchanged for four hundred million years: thick deep-blue scales, each with fine engraved ridges and scattered irregular ivory-white blotches, a heavy jaw, a large round eye with a reflective pale-gold iris and round black pupil, fleshy, limb-like lobed fins held out like slow-walking legs, and a broad three-lobed tail with a small extra tassel at its end. Deep slate and midnight blue with cream spots and dull bronze glints. Ancient, solemn, unimpressed.

## By depth

Color goes away with depth, and the art follows it.

| Where | Palette | Background |
|---|---|---|
| Above the water, and the sunlit part | Vermilion, burnt orange, apricot, cream, ochre, with teal shadows | Transparent |
| Far off in open water (whales) | A flat silhouette in one blue (`#0c4560`) that's barely darker than the water, with a few lighter engraved lines | Transparent |
| The dark (squid, jellyfish, anglerfish) | Pale blues and blue-grays that glow, with at most one ember of orange | **Pure black** |

For the last, swap the style paragraph's sentence about transparency for "against pure flat black (#000000), with no particles, because black will be made transparent", and attach `squid` or `jellyfish` instead. The art script turns how bright it is into how opaque it is (`glow`), which looks like light in water. A cutout doesn't.

> **Giant squid:** one giant squid (Architeuthis) against pure flat black (#000000), very tall portrait framing, hanging vertically, mantle and fins at the top, one enormous pale eye at about a third of the way down, eight arms and two very long feeding tentacles trailing down in slow elegant curves to near the bottom. Drawn as a faint spectral natural-history engraving in cold pale blue and blue-gray lines on black, with just a breath of dusty rose in the mantle. Exquisite suckers.

These were drawn the same way, with `squid` and `anglerfish` attached, and each ended with "It glows in complete darkness: drawn against PERFECTLY PURE FLAT BLACK (#000000) with no stars or particles, because black will be made transparent."

> **Barreleye:** a barreleye fish (Macropinna microstoma), side view, facing left, landscape framing. Its whole forehead is a clear, glassy transparent dome like a cockpit canopy, and inside it, plainly visible, are its two tubular eyes: big luminous emerald-green domes pointing upward. Small pointed mouth, dark nostril spots where eyes would be expected, deep blue-black scaled body with large plates, and broad, delicate fan-like fins with fine rays spread like wings. Rim-lit in cold pale blue and blue-gray lines, with the green eyes and the glass dome as the brightest things. Strange, wise, like something from another planet.

> **Vampire squid:** a vampire squid (Vampyroteuthis infernalis), three-quarter side view, drifting, landscape framing, head at the left and facing left, the cloak billowing open behind and below it to the right like an opera cape caught mid-turn, its hem in long, elegant, rippling S-curves, some folds turned back to show the lining, arm tips trailing in fine curls at different lengths. NOT bat wings: no stiff ribs and no pointed scallops. A soft, smooth mantle that flows into the head with no neck, collar or ridge: a full, rounded bell, about as long as it is wide, that extends well beyond the eye to the upper left, away from the arms. Two broad, thin, rounded paddles of fins with fine rays, in its rear third, far from the eye, sweeping backward, like a squid's fins or a sea turtle's flippers, NOT round mouse ears, NOT on stalks; eight arms joined for most of their length by a deep web, and along the inside of each a single row of small round suckers, flanked by pairs of SOFT, slender, tapering filaments like eyelashes or the fringe of a shawl, which are NOT teeth, claws, thorns or hooks. One very large eye, set INTO the side of the head and flush with it: a deep, glassy, limpid globe, pale ice blue at its rim and sinking to a wide, soft-edged, round, dark pupil. NOT a human eyeball, NOT bulging, NO iris fibers, NO eyelids. Velvety oxblood, garnet and deep crimson outside, with violet and indigo shadows; the lining a luminous dusky rose and apricot going to plum. A thin rim of cold moonlit blue along the upper edges, and a soft little point of pale blue light at the tip of each arm. Gothic, sumptuous, and gentle despite its name: a shy aristocrat in an opera cloak.

> **Gulper eel:** a gulper eel (Eurypharynx pelecanoides), side view, facing left, very wide landscape framing. An enormous loosely hinged mouth, far bigger than its body, open like a pelican's pouch or a billowing parachute of thin, veined, translucent skin; a tiny eye right at the tip of its snout; and a long, whip-thin body trailing away to the right in slow loops, ending in a fine tip with a small pink-orange glowing light. Cold pale blue, blue-gray and violet engraved lines. Absurd, eerie and graceful, like a ghost's opera bag.

> **Ghost shark:** a ghost shark, a deep-sea chimaera (Hydrolagus trolli), side view, gliding to the left, landscape framing. Smooth, pale, scaleless silvery blue-gray skin with a network of fine dark stitched lines across its head and face like seams on a rag doll or a map, a blunt rounded snout, a very large, luminous pale-green eye, a tall spined dorsal fin, huge wing-like pectoral fins held out in mid-flap like a bird's, and a long body tapering to a thread-thin tail. Cold moonlit blues and pearl grays with violet shadows. Spectral, patient, mournful.

> **Comb jelly:** a deep-sea comb jelly (a lobate ctenophore like Bathocyroe), three-quarter side view, landscape framing. A clear, glassy body shaped like a pair of folded lobes or an opening lantern, almost invisible but for its edges, and eight rows of tiny beating comb plates running down it that break white light into moving rainbows: ruby, gold, green, cyan and violet, in crisp beads of light. A faint ember-orange core. A few long hair-fine trailing threads. Fine pale blue engraved contours. Like blown glass with an aurora running along it.

> **Black dragonfish:** a Pacific black dragonfish (Idiacanthus antrostomus), side view, facing left, very wide landscape framing. A long, slender, eel-like ink-black body in one sinuous curve, outlined by rows of small blue photophores like the lit portholes of a night train, a fierce head with glassy needle teeth, a bright glowing blue-white patch behind its round eye, and a very long, delicate barbel hanging from its chin that ends in a small warm orange lure. Cold blue rim-light lines. Sinister and beautiful.

## What goes wrong

Look at each one closely before using it, zoomed in on its face.

* **References leak.** With the cuttlefish attached, the seadragon, lionfish, and sunfish all got its W-shaped pupils, and had round ones painted over them by hand. Say "round black pupil", or attach drawings of animals with the same kind of eye, like `shark` and `turtle`.
* **Speckles.** "Stippled engraving" gives sand and rock a texture that looks like noise once it's stretched across a page. Ask for it to be "smooth and silken, NOT speckled, grainy or noisy", with "clean, confident engraved lines" and "soft, painterly gouache shading between".
* **It's never more than about 2172 pixels wide,** however large a picture it's asked for, and the sea floor's as wide as the window. So that one was drawn whole, and then cut into three overlapping 3:2 pieces that were each enlarged to 1536 by 1024 and redrawn as "the SAME picture at full, crisp resolution", with everything "at EXACTLY the same place, size, shape, brightness and color". They came back within a pixel or two. They were joined by matching each one's tone to the whole's, and cutting along where neighbors were the most alike.
* **Crowds.** Asked for a school of fish, it draws a few big ones. Ask for several, cut out those that don't touch, and put the crowd together in the art script (`school`, from `fusiliers`).
* **Low effort.** Most of these were made with Codex's effort set to low, which is fine for one animal on its own. For something that's hard to get right, like the marbled paper behind contact sheets, set `model_reasoning_effort` to high, and ask it to look at what it made and try again if it's "blurry, generic, has a focal point" and so on, "up to three times, and keep the best".
* **Octopuses get a face.** The blanket octopus came back with a dog's muzzle and a mouth. What fixed it was an edit with one whose head was right attached (`argonaut`), and "a soft, smooth, rounded bag-like mantle, with no snout, no nose, no lips and no mouth visible anywhere", with the arms coming "directly from just below and in front of the eye, where a face would otherwise be".
* **Plastic.** The first vampire squid looked like a 3D model from a game: speckled, rubbery skin, a human eyeball, and rows of claws. It'd been asked for "soft pointed spines", on black, at low effort. The second was at high effort, with `blanket`, `dumbo`, and `anglerfish` attached (but leave out `dumbo`; see below), on transparency, and described what its parts are like to touch (silk, eyelashes, a shawl) and what they aren't (claws, bat wings). The inside of its cloak is a lighter color than the outside, which is what makes its folds readable when it's small.
* **Relatives leak too.** With the dumbo octopus attached, and fins "like little ears", the vampire squid got a dumbo's short head with mouse ears on top. Don't attach a close relative, or compare a part to something that it isn't. Two rounds of edits fixed it, and kept the rest of the drawing: one to move the fins to the end of the body, with the old drawing attached only for its proportions, and one to make the body plumper.
* **Attach what it'll be standing on.** The octopus's jars had a crop of `seabed` attached, with "match its style and light exactly", and came back with the same contour lines and cold rim light, in silt that blends into it. "No brass" and "smooth and silken, NOT speckled, NOT stippled" kept them from looking like props.
* **Drawing something again, larger.** A tiny drawing, enlarged until it's soft and attached by itself, comes back crisp and otherwise the same, if it's asked for as an edit: "Redraw it at high resolution as the SAME drawing", with "same outline, same pose, same number of parts". That's how the small fish and the plankton got their `-large` ones.
* **Seeing the rest of something.** `buoy-whole` is the same buoy as `buoy`, which is only drawn from the waterline up. It was made by attaching that, and asking for "the whole of" it, "lifted out of the sea". Its chain came back too long for its place on the page, so some links were cut out of it.
* **Symmetrical things come out bent when they're drawn at an angle.** The first bottle's neck went in a different direction from its body. Asking for it exactly level, as "a solid of revolution" around "one single perfectly straight horizontal centerline", fixes that, but it comes back looking like a technical drawing, without any charm. What worked was to keep the bent one, turn it level, and straighten it: draw its outline's top edge mirrored over its bottom one to see where it's off, and move pixels until they're about the same. The wobbles in the glass can stay. The art script tilts it back (`bottle`).
* **Words with two meanings.** A cap with "a small stubby peak" came back with a visor.
* **Listing what isn't there works,** so the style paragraph does it a lot. Without it, there are bubbles, seaweed, shadows, and captions.
* **It looks good big, but not small.** They're 200 to 500 pixels wide on the page. A clear silhouette matters more than detail.
* **Orange on orange.** Something that goes on top of other art, like the crew's hats, has to be a different color than the palette's, or have an outline.

### On deck

What's beside the title of a page without a date stands on the edge of the chart, in the sky, so it needs something to stand on. Animals that belong in the water look lost there.

* **Ask for a flat bottom.** The marmot on `/john-muir-trail` was drawn with "the boulder's bottom edge is one clean nearly straight horizontal line", and sits right on the edge.
* **Or have it come up from behind the edge.** The moray on `/human` that turns out to be a robot was "cut off in one perfectly straight horizontal line, because it's coming up from behind the edge of a map there". An earlier try, a fish on a museum stand, was too still: what makes this one work is that it's in the middle of something.
* **Machines are steel, not brass.** Without "NOT brass, NOT steampunk, NO clock gears, NO vacuum tubes", robots come back as clockwork. "It is a robot that was wearing an animal: no blood, no flesh, no gore, only skin and clean metal" keeps what's torn from being gruesome. If there's a light in it, its place in the drawing is in the CSS, for the pulse (`soundings_thing_moray`), so measure it again after drawing another.
* **Start from what the page says.** The marmot's from its story, and so are the trail mix and shooting stars. The first drawing there, of boots and a backpack, could've been about any trail.
* **Photos of the real thing can be attached too,** with "only for what the real thing looks like, not for style".

### People

The divers are Astrid, from Dead Letters, and Ned, so that there's someone to follow down. Hers is `diver-astrid`. She was drawn with three attachments: the first diver (`diver`), for the pose and the line, and two of her from `originals/themes/dead/`, cropped to her head, for her face and hair. Nearly all of her is a silhouette in ink, and only her hair, face, and lips are in color, which is why she can be told apart at 300 pixels wide. What to keep if she's drawn again: a honey-blonde bun with loose strands, winged eyeliner, blue eyes, red lips, a small silver crescent moon, a full wetsuit, and a calm half smile. Attach pictures of her without things in her hair, or they come along too. The same goes for the pose: she got the first diver's build and the creases in his suit with it, which took an edit to fix. Attach her own drawing from now on, and say that the wetsuit's smooth.

Ned (`diver-ned`) was drawn from hers, with a paragraph about him in place of the one about her: a ruggedly handsome man in his mid thirties with a face of his own, short, thick, tousled dark-blond hair pushed up and forward into uneven spikes, light stubble, and a wry half smile. Whoever's drawn from someone else gets their build too, in both directions, so look at that first, and have it edited if it's wrong ("Change only his build from the waist down ...").

Two things in both came out wrong, and were fixed later. Their regulators ran into the bottom of their chins, so look at where the hose goes. They're in their mouths now, with their lips still showing around the mouthpiece. Ned's legs also ran straight into his fins, so he has slip-on fins now, and bare ankles. Hers don't. Foot pockets like `diver`'s, with a cuff, looked like socks. What worked was a photo of a real slip-on fin, "ONLY for how that kind of fin is built", and describing it as a shoe: "a low, close-fitting, molded rubber slipper, like a ballet flat or a loafer", whose opening is "entirely BELOW the ankle bone".

An edit always changes a little of everything, faces included. To keep the rest exactly as it was, only the part that changed was taken from the edit, and blended into the original along a soft edge where nothing's going on (a shin, a cheek). For something as small as a mouth, crop to the head and enlarge it before asking for the edit, which gets a more detailed drawing.

On the boat (`resting-astrid`, `resting-ned`) they're drawn from the waist up with folded arms, "cut off in one clean, perfectly straight horizontal line just under the forearms, because the boat's rail goes there", and simple enough to read at 60 pixels wide.

The torch has to be at the right edge. How far down it is goes in `data-torch`, so that the beam starts there.

To fix something small, attach the drawing and ask for an edit of it ("the very same animal, same pose, only ..."), or paint over it.

## Putting it on the page

1. Save the original, as a WebP with transparency, to `originals/themes/soundings/`:

       magick seadragon.png -quality 94 ../../originals/themes/soundings/seadragon.webp

2. Add it to `ART` in `scripts/theme_soundings_art.py`, with how wide it should be, and for phones. About 1100 and 700 is right for something beside a title. Use `trim(solid(load(...)))`, which cleans up its transparency (they come back with everything a little see-through, which can't be seen but makes files up to a third larger), or `trim(glow(load(...)))` if it's on black. Then make it, which prints its width and height:

       uv run scripts/theme_soundings_art.py seadragon

3. Add it to the partial for where it goes, with that width and height:
   * Beside anything with a date: `views/_soundings_creature.tmpl.html`, and by name at its depth in `soundingsCreatures` (`soundings_depth.go`). They take turns, so adding one changes who's beside older pieces at its depth.
   * At the top of an index: `views/_soundings_survey.tmpl.html`.
   * On deck: `views/_soundings_deck.tmpl.html`.
4. Place it in `theme_soundings.css`, next to the others of its kind, for desktops and for phones. It can't be behind writing, and it should move slowly, at a different speed than its neighbors.
5. Give it a hat: an entry in `HATS` in `soundings.js` for where its head is (see "The crew" in `docs/themes.md`).
6. Add it to the inventory on `/deep`, in `content/deep/_meta.toml`, with its Latin name, its real size, and something to say about it.
7. Look at it in light and dark mode at 390, 820, 1024, 1440, and 1920px wide.

`go test .` fails if the art for a creature is missing, or if it isn't in the inventory. It only checks its width and height there, and not in the partials, where they only make the page jump as it loads if they're wrong.
