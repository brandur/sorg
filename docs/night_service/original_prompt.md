# Night Service

Build **Night Service**, a third opt-in theme for my personal site, [brandur.org](https://brandur.org), in the existing [brandur/sorg](https://github.com/brandur/sorg) checkout. Give it the route `/sleeper`. Implement it, run it locally, and refine it in a browser. Leave publishing to me.

Start by opening the supplied **night-service.png** at full size. It’s the art direction for the desktop cover. Read my [essay on a second golden age of web design](https://brandur.org/fragments/2nd-golden-age), visit [Sequences & Shutter](https://brandur.org/shutter) and [Dead Letters](https://brandur.org/dead), and inspect `docs/themes.md` and the current theme code.

I want someone to notice a woman turning a page in a train window, wonder how the hell the site works, and spend the next half hour in View Source.

## The scene

It’s 23:14 somewhere in the Alps. A European sleeper is making its way through the snow. You’re travelling alongside it, close enough to see what everyone’s doing inside. The carriage holds perfectly still relative to the reader. The world slips past behind it.

Combine the intricate pixel art of a late-1990s Japanese adventure game with the precision of a Swiss railway timetable. The emotional center of the picture is the difference in temperature between the mountains and the dining car. It should look bitterly cold outside and like the nicest place in the world to have a glass of wine inside.

Match the reference’s composition closely.

- **Sky.** Small, crisp site navigation. A winged railway emblem beside brandur.org. An enormous, tightly kerned, forward-slanting cream “Night Service” wordmark with three orange speed lines. A crescent moon, sharp violet peaks, black firs, and a village picked out in a few amber pixels.
- **Carriage.** One exquisitely drawn midnight-blue sleeping car in strict side elevation, running edge to edge. A single vermilion stripe, snow on the roof, overhead wires, a beautifully observed undercarriage. Eight windows, each a tiny film still. Give me wood panelling, brass lamps, red curtains, glassware, coat hooks, and luggage that looks like it belongs to someone.
- **Departures.** Carry the midnight blue straight down into the writing. A clock, thin rules, an orange route line with ivory station dots, amber monospaced dates, generous sans-serif titles, and small section labels. Populate it with real recent work from the generator. Keep the first departure visible on an ordinary laptop.

Use crisp, deliberately limited-color pixel art for the scene and sharp, selectable web typography for the writing. Preserve the uninterrupted horizontal composition. Avoid floating cards, rounded panels, game controls, and decorative interface clutter.

## Every window has a story

Treat these as working destinations. Follow the reference from left to right.

| Window | Destination | A small action |
| --- | --- | --- |
| Woman reading | Articles | She turns a page under the lamp. |
| Man at a typewriter | Atoms | The carriage returns and the sheet advances. |
| Waiter | Newsletter | He brings a folded letter on a silver tray. |
| Couple over wine | Fragments | One leans in to hear the end of a story. |
| Photographer | Sequences | He raises the camera as the village passes. |
| Closed blind | A secret | Lift it and find Astrid from Dead Letters travelling incognito. |
| Luggage rack | Uses | A camera strap sways from a leather case. |
| Sleeping passenger | Now | The blanket rises and falls almost imperceptibly. |

Make the link between the navigation and the illustration discoverable. Hovering or focusing “Sequences” lights the photographer’s compartment. Focusing the compartment highlights its name in the navigation. Keep ordinary labeled links available on touch screens and keyboards. Stats and About stay in the main navigation.

## Make the train move

Build the scene from separate, text-free layers. Use one shared distance travelled to drive the wheel rotation and the passing scenery. The ridge barely drifts, the village moves a little faster, and nearby poles sweep past. Preserve crisp edges and a consistent pixel grid. Let the passengers move independently, with long, irregular pauses.

The detail I’d spend time getting right is the photographer’s window. **You can see the mountains through the far side of the carriage.** The landscape in that little opening must line up with the landscape above the roof. When the train enters a tunnel, the glass goes dark and catches the reflection of his face. A few seconds later the valley opens up again.

Light mode is the same journey on a summer morning. Green alpine meadows, blue shadows, bright snowfields on distant peaks, sunlight coming through the opposite windows. Keep the carriage geometry identical so the scene can change around the passengers. Honor the site’s Light, Auto, and Dark settings.

## Give the writing a railway network

The departure board is chronological. Reading routes are editorial. Start with one complete line, **The Postgres Local**.

1. 2015 — [Postgres Job Queues & Failure By MVCC](https://brandur.org/postgres-queues)
2. 2017 — [Transactionally Staged Job Drains in Postgres](https://brandur.org/job-drain)
3. 2023 — [River](https://brandur.org/river)

On each article, show a restrained route diagram with the current stop, previous and next stops, and any connections. Keep route definitions in one small, editable file keyed by canonical paths. Let a piece belong to multiple lines. Make enough room for long titles and let code, prose, and photographs take priority. Once I’ve settled in to read, most of the train should be out of sight.

One optional delight. If I leave an article halfway through, tuck an orange ticket into the woman’s book. When I come back, let me use it to return to the nearest section heading. Remember that ticket locally.

## Engineering and finish

- Follow the existing theme conventions for the cover, `?sleeper` links, persistence, exit control, search, and styling across the site. Preserve canonical URLs. Keep theme assets out of the default page load.
- Use the PNG as a visual target. Create reusable scenery, carriage, and passenger assets. Keep all navigation, article lists, and routes in semantic HTML. A screenshot covered with hotspots won’t capture what makes this work.
- On phones, frame two or three windows at a useful scale and let visitors swipe along the carriage. Keep vertical scrolling natural. Make the next compartment visibly peek in. Reflow the timetable around long titles.
- Make the stationary scene beautiful. Provide a pause control, honor reduced motion, and stop animation when the scene is offscreen. Load only the art needed for the active mode and viewport.
- I have a few days for this. Prioritize the cover at rest, the working compartments, the departure board, and one complete reading route. Then spend the remaining time on the illusion of travel and the little discoveries.
- Run the repository checks. Compare the rendered desktop cover with the supplied image at 1536 × 1024. Inspect phone and tablet layouts, both appearances, keyboard navigation, reduced motion, and a long article. Make a visual refinement pass. Show me screenshots, explain the most interesting trick, and flag anything unfinished.
