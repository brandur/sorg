# Crying art

`/crying` is a quote from *Flow My Tears, the Policeman Said*, over a painting of the kind of city it's said in, with traffic flying through it. Flying cars are called quibbles in the book.

There's no drawing behind it. `scripts/crying_scene.py` is a small ray tracer with a city of tens of thousands of solids, and `scripts/crying_art.py` paints over what it sees one stroke at a time. Never edit what's in `content/images/crying/` by hand.

    uv run scripts/crying_art.py                         # everything, in a couple of minutes
    uv run scripts/crying_art.py near                    # only what's named
    uv run scripts/crying_art.py --raw --out tmp/crying  # the scene before it's painted
    uv run scripts/crying_art.py --out tmp/crying        # somewhere else, to compare

It's seeded, so it paints the same picture every time. Each name makes an AVIF, and a WebP for browsers without it. Browsers keep old pictures, so do a hard refresh.

## Day and night

The page is at sunset in light mode, and in dark mode it's late on a rainy night. It uses the site's own setting and toggle (`views/_dark_mode_js.tmpl.html`), so it's whatever a visitor chose elsewhere. It's one city: `city-night` and `near-night` are the same solids from the same place, with other light (`night` in `sky`, `facade`, and `trace_city`), and walls that are wet (`paint_city`). After changing the city, paint all four.

They're CSS backgrounds rather than `<img>`s so that a browser only downloads the one it shows. The other is downloaded when a visitor reaches for the toggle, so that one can fade into the other. Rain is a canvas over everything, and the script darkens traffic by itself, so there's no night version of `traffic`.

## The page

The painting is in layers, from back to front, all placed in fractions of the painting (`pages/crying.tmpl.html`, `content/stylesheets/crying.css`):

1. `city`: everything past the cross street.
2. A canvas with traffic (`traffic`), which moves in the scene's own 3D space. `FOCAL`, `VANISH_X`, and `VANISH_Y` in the page's script must match `FOCAL` and `VANISH` in `crying_scene.py`, or it'll fly into walls. Lamps and the police's beacons are drawn as light on top.
3. `near`: the closest towers, which traffic goes behind. The one on the left is dark and loosely painted because the words go on it, so keep it that way.

On tall screens, the words are below the painting, and `edge` is a mask that has its bottom run down the page. Nothing moves for visitors who prefer reduced motion.

The words are in Jost, which is like Futura (`content/fonts/jost`, cut down to Latin). Tears fall from the "y" and "g" of "You're crying", one every nine seconds or so (`.crying_tear`). They're placed for that font, so they have to be moved if it changes.

## Keeping it light

* **Downloads:** art is painted at 2880 wide but saved smaller (`SIZES` in `crying_art.py`), since paint hides the difference. The city's `-small` is for phones, and for small screens that aren't dense. Gradients in `crying.css` stand in for the painting until it's there.
* **Traffic's canvas** only covers the canyon, `LEFT` and `WIDTH` in the page's script, which must match `.crying_traffic` in `crying.css`. `CELL_WIDTH`, `CELL_HEIGHT`, and `METER` are for the size that `traffic` is saved at, which is half of what it's painted at.
* **Slow computers:** if too many frames are late, the script draws less (`EFFORTS`): fewer pixels, then less rain, and at most about 30 frames a second. It stops completely when the painting is scrolled out of view.
* **To check:** in Chrome's developer tools, slow the CPU down by 6 times in the Performance tab. It should stay at 60 frames a second.

## What the signs say

Those for things in Philip K. Dick's books:

| Sign | Meaning | From |
|---|---|---|
| TAVERNER | Jason Taverner, singer and television host | *Flow My Tears, the Policeman Said*, whose main character he is |
| HEATHER HART | Another singer, and his lover | The same |
| POL | The police | The same |
| QUIBBLES | Flying cars, like all of those going by | The same |
| わが涙 (*waga namida*) | "My tears" | Its title in Japanese, 流れよわが涙、と警官は言った |
| UBIK | A product that comes in a spray can, among other forms | *Ubik* |
| 人造羊 (*jinzō hitsuji*) | Artificial Sheep | A nod to *Do Androids Dream of Electric Sheep?* |
| 夢電機 (*yume denki*) | Dream Electric | The same |
| 記憶屋 (*kiokuya*) | The Memory Shop | A nod to "We Can Remember It for You Wholesale", which became *Total Recall* |
| Eyes | You're being watched | The police state that most of them are set in |

And businesses that are made up:

| Sign | Meaning |
|---|---|
| 電脳薬局 (*dennō yakkyoku*) | Cyberbrain Pharmacy |
| 火星航空 (*kasei kōkū*) | Mars Airlines |
| 月面銀行 (*getsumen ginkō*) | Bank of the Moon |
| 星雲重工 (*seiun jūkō*) | Nebula Heavy Industries |
| 未来交通 (*mirai kōtsū*) | Future Transit |
| 量子酒場 (*ryōshi sakaba*) | Quantum Bar |
| ネオン湯 (*neon yu*) | Neon Baths |

Not all of them can be seen. Some are around corners, behind others, or too far away to read.

## Changing the painting

* **More or less abstract:** the list of brush sizes given to `paint` in `paint_city`, largest first. The smallest has the most effect. `detail` is where small ones are allowed, and `jitter` is how far colors stray.
* **The city:** `City` in `crying_scene.py`. `build` places everything, `dress` is what sticks out of walls, and `facade` draws windows. What makes it look large is that its details are small, so be careful about making them bigger. The random numbers are used in order, so adding something in the middle changes all that comes after it.
* **Parking:** the book has fields of parked quibbles on roofs, so `parking` puts some low in the canyon, where they're looked down on, with `garage`, and more on the landing platforms. `park` is one quibble. It has random numbers of its own and goes last, so changing it leaves the rest of the city alone.
* **Color:** mostly from light, in `sky` and `trace_city`, and from `expose` in `crying_art.py`, not from what walls are made of (`WALLS`). Keep those dull, or it looks like a toy.
* **Signs:** `signs`, with their words in `SIGN_WORDS`. `bright` makes one glow more than others. The Japanese ones are in Zen Maru Gothic Bold, cut down to the characters they use in `originals/crying/zen_maru_gothic.woff2`. To use others, download it from Google Fonts and cut it down again with everything in `SIGN_WORDS`:

      uvx --from 'fonttools[woff]' pyftsubset ZenMaruGothic-Bold.ttf --text="わが涙夢電機..." --flavor=woff2 --output-file=originals/crying/zen_maru_gothic.woff2

* **Quibbles:** the book never quite says what they look like, but they have bucket seats, steering wheels, and engines that need gas, they drive on streets, and they go straight up with rotors that adjust. One that's wrecked is like a "wounded, half-dissolved insect". So ours are sedans from the seventies with rotors on jointed arms. `quibble` has their shapes, `rotor` where the rotors are, `spin` how they blur, and `painted` what's painted on them. `TRAFFIC` in `crying_art.py` has their colors, and `MANY` in the page's script how many there are of each, in the same order. Some are from the book: Heather's Rolls, the hotel clerk's old one with a headlight out, the police's gray and black vans, and Jason's, which is custom, so there's only one.
* **The card** for Twitter and the like is put together from the finished art. They keep an image for as long as its address is the same, so give a changed one a new name, in the script and on the page.
