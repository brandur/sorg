# Stats

`/stats` shows who visits the site: humans, feed readers, and bots, over the
last year, plus the most read writing, the top pages and bots, where people
connect from, and how well CloudFront's cache does. It's built from CloudFront's logs, boiled down into one small summary a day.

## Where things live

| What | Where | Kept |
|---|---|---|
| Raw CloudFront logs | `s3://logs-brandur/brandur.org/` (us-west-2) | 365 days, by a lifecycle rule on the whole bucket |
| Daily summaries | `s3://brandur.org-stats/` (us-east-1) | Forever. Private and versioned |
| Local copy of summaries | `STATS_DIR`, default `./tmp/stats/` (gitignored) | Until deleted. Copied from S3 |
| Downloaded logs | `STATS_LOGS_DIR`, default `./tmp/logs/` (gitignored) | Delete after use |

Summaries are **not** in the repo. Once a day's raw logs expire, its summary
is the only record of it, so don't empty or delete the stats bucket, or add an
expiry rule to it. Versioning means an overwritten or deleted summary can be
recovered from a previous version.

CI's AWS user, `brandur-org-user`, gets access through the managed policy
`brandur-org-policy`: everything on `brandur.org-stats`, and read access to
`logs-brandur/brandur.org/*` (`s3:ListBucket` with an `s3:prefix` condition,
plus `s3:GetObject`). A managed policy keeps at most five versions, so adding
one means deleting the oldest.

## How a day gets onto /stats

sorg CI runs on every push to master and daily at 04:10 UTC. In its production
job, it does what `make stats-update` does, in two halves: `make
stats-summarize` (steps 1 to 4) before building, and `make stats-upload` (step
5) after checks have passed and the site's been deployed. In
`scripts/stats_update.sh`, those:

1. Syncs every summary from S3 into `STATS_DIR`. Only new ones download.
2. Runs `sorg stats-missing --log-patterns` to find days in the last
   `STATS_DAYS` (default 7) that have no summary yet but whose logs should all
   have arrived. That's 4 hours after the UTC day ends (`statsLogDelay` in
   `site_stats.go`), since CloudFront can deliver logs late. It prints
   filename patterns for those days' logs: `*.<date>-*.gz`, plus the first hour
   of the next day, since a log file can straddle midnight.
3. Downloads only the logs matching those patterns, in one `aws s3 sync`.
4. Runs `sorg stats-summarize`, which reads each day's logs and writes
   `STATS_DIR/YYYY-MM-DD.json`. Days with no logs are skipped.
5. Uploads new summaries with `aws s3 sync --size-only`, so existing ones
   aren't uploaded again.

Then the build reads every summary in `STATS_DIR` and renders `/stats`. The
development job only runs `make stats-sync`, so the two jobs don't both write
to the bucket.

A summary is never rewritten by an update once it exists. To redo a day (say, after
changing the classification rules), delete its summary from S3 **and**
locally, then run `make stats-update` (with a large enough `STATS_DAYS` if
it's more than a week back). Days whose logs have expired can't be redone.
The oldest day that still has logs is usually partly expired, so don't redo
that one either: compare the new summary's requests to the old one's.

## Local development

```sh
make stats-sync    # copy summaries from S3 into ./tmp/stats
make build         # /stats is built from ./tmp/stats, no network needed
```

Without a local copy, the build still works and `/stats` says there are no
stats yet. Run AWS commands through direnv so that they pick up credentials:
`direnv exec . make stats-sync`.

`STATS_DAYS=365 direnv exec . make stats-update` backfills everything that
still has logs. A full year is about 1.9 GB of logs and took about 20 minutes.
Delete `./tmp/logs` afterwards.

## Traffic right now

```sh
direnv exec . make stats-now                  # the last 6 hours
direnv exec . make stats-now STATS_HOURS=12   # up to 24
```

`/stats` only has whole days, so this prints humans and page views over the
last few hours, next to the same hours yesterday and a week ago, plus top
pages and referrers. `scripts/stats_now.sh` downloads only the logs for those
hours into a temporary directory, which it deletes when it's done, and
`sorg stats-now` (`site_stats_now.go`) reads them. Nothing is saved or
uploaded.

It ends 10 minutes ago (`statsNowLogDelay`), since logs take a few minutes to
arrive: checked in December 2026, a new file came every 5 minutes and every
line was in S3 within about 6. If CloudFront is running late, the latest hour
looks too low.

It uses the same rules as `/stats`, but only sees what a visitor did during
the period, so numbers don't quite add up to a day's. As in summaries, a
referrer needs two visitors to be listed.

## What a summary holds

`internal/stats` turns a day of logs into a `stats.Day`, written as compact
JSON. It holds more than `/stats` shows, since it's all that's left after a
day's logs expire. The original fields are:

```json
{
  "date": "2026-12-23",
  "kinds": {
    "human": {"bytes": 0, "page_views": 0, "requests": 0, "visitors": 0},
    "feed": {...}, "bot": {...}, "unverified": {...}
  },
  "bots": {"Googlebot": 1234},
  "feeds": {
    "/articles.atom": {"fetches": 5, "readers": 1, "subscribers": {"Feedly": 805}}
  },
  "pages": {"/idempotency-keys": {"views": 6, "visitors": 4}}
}
```

* **kinds:** totals for each kind of visitor.
* **bots:** requests by bots that say they're bots, by name, top 200 a day.
  Names have trailing hex IDs stripped (like
  `amazon-Quick-on-behalf-of-44c384ef`), since some identify a customer.
* **feeds:** for each feed, fetches, aggregators' reported subscriber counts
  (the highest a day per aggregator), and other readers, each counted once.
* **pages:** human page views and visitors by path, top 1,000 a day by
  visitors, with each page's top 10 `referrers`.

`"version": 2` added these. Summaries of days whose logs had already expired
have no version and none of them:

* **In each kind:** `hourly_page_views` and `hourly_visitors` (24 numbers, by
  UTC hour), and `statuses` (requests by HTTP status).
* **bot_pages:** the 250 pages viewed most by bots and unverified browsers,
  with the top 10 bots for each. This is what AI assistants read.
* **browsers, devices, systems, pages_per_visitor:** numbers of humans.
  Browsers have a major version. iPads mostly say they're Macs.
* **cache:** requests and bytes by CloudFront's cache result, each with a
  `ttfb` histogram of time to first byte whose bounds are `stats.TTFBBounds`.
  Use the histograms to work out percentiles over many days, since a day's
  percentiles (in the top-level `ttfb`) can't be combined.
* **locations:** requests, and the humans who made one, by the airport code of
  the CloudFront edge location.
* **missing:** 404s by path, top 200, and how many humans hit them.
* **referrers:** human page views by the hostname that linked here, or `none`
  or `self`. The rest of the URL is dropped.
* **types:** requests and bytes by file extension, or `page`, `api`, `other`.
* **unverified:** which checks unverified browsers failed, joined by `+`.

Clients can send anything as a referrer or missing path, so one is only kept
if it looks clean and at least two visitors sent it. Search terms, query
strings, and anything that could link a visitor across days are left out on
purpose. When adding a field, raise `stats.Version`, and backfill while the
logs still exist.

Summaries never hold IP addresses or full user agents. A **visitor** is an IP
address and user agent on one UTC day. That pairing is held only in memory
while summarizing, and only counts are written. The page is public, and so
is anything rendered from a summary, so keep it that way.

## Kinds of visitor

Each visitor's whole day of requests decides its kind (`visitor.kind` in
`internal/stats/stats.go`). Only responses with status 200, 206, or 304 count.
A request is a **feed** if its path ends in `.atom`, a **page** if it has no
extension or ends in `.html` and isn't under `/api/`, and an **asset**
otherwise (search API calls included). In order:

1. **Human:** a browser user agent that viewed 1 to 50 pages, loaded at least
   one asset, and used HTTP/2 or HTTP/3. This deliberately undercounts:
   scrapers posing as browsers rarely do all of that, but neither does someone
   whose browser has every asset cached. CSS and fonts are cached for a year
   and photographs for 30 days (see "Caching" in `docs/deployment.md`).
   Replaying December 2026's logs with those times, and 30 days for images too,
   1% of humans a day would no longer have counted, or 2.5% if CSS had never
   changed.
2. **Feed:** a user agent that says it's a feed reader (`feedReaderRE`).
   Scripts polling a feed with a generic HTTP library are bots.
3. **Bot:** any other user agent that isn't a browser.
4. **Suspicious** (`unverified` in summaries and code): a browser user agent
   that didn't act like a human's browser. These are mostly disguised
   scrapers, and charts show them with bots.

The rules and their edge cases are tested in `internal/stats/stats_test.go`.
When changing them, check them against a real day of logs, and expect to redo
summaries.

## Rendering

`renderStats` in `site_stats.go` reads every summary (`readStatsDays`), builds
a `statsPage` (`buildStatsPage`), and renders `views/stats/index.tmpl.html`.
In incremental builds it only re-renders when a summary, the template, or the writing it lists has changed.

* **Tables:** unique visitors by kind (the last day, and 7-, 30-, and 365-day
  averages), most read writing over 30 days and all time, feed subscribers on
  the last day, and the top pages and bots over 30 days. Writing is matched to
  its title by path (`statsTitles`). Only paths matching `statsPathRE` are
  ever shown.
* **Charts:** page views by every kind of visitor, then unique visitors for
  humans, feed readers, and bots with suspicious browsers, each over the last
  365 days with its own scale. After each writing table, small charts show
  the top six pieces' human visitors, over 90 days for the 30-day table and a
  year for the all-time one, with a dashed line when a piece was published.
* **Spikes:** the busiest days for humans, at least a week apart and twice a
  typical day, are numbered on the Humans chart and explained below it with the
  day's top page and the site that sent it the most readers (`statsSpikes`).
* **Referrers, AI assistants, and bots:** names and kinds are in
  `site_stats_names.go`. Add to it when something new shows up in the tables.
  AI assistants are bots that fetch a page because someone asked about it.
* **Christmas:** `views/stats/_christmas.tmpl.html` adds lights, and snow that
  settles on the charts, from December 20 to 11 AM on January 1 every year. The
  browser checks the date, so it needs no build. `/stats#xmas` shows it at any
  time. In the Sequences & Shutter theme, where it's too much along with the
  rest, that's the only way to see it. Settled snow is on a canvas in each chart, so that it scrolls with it
  on phones, and falling snow is on one fixed over the page.
* **Map:** a dot for each edge location, whose area is its share of humans.
  Positions come from `internal/stats/airports.csv` (OurAirports, public
  domain). The outline in `views/stats/_land.tmpl.html` is Natural Earth's
  1:110m land (public domain), simplified and rounded, in an Equal Earth
  projection that has to match `Airport.MapPosition`. A location that isn't in
  the CSV is listed by its code and left off the map.
* **How it's served:** bars of cache results, time to first byte, and bytes by
  file type over 30 days for every kind of visitor, each with a year's chart.
  Days without version 2 data are left out.
* **How charts are drawn:** SVG generated at build time in a 100 by 100
  viewBox stretched to the page's width (`preserveAspectRatio="none"`), so
  every coordinate is a percentage. Axis labels, the hover dot, and the
  tooltip are HTML positioned by those percentages, so they aren't stretched.
  Missing days are zeros (`statsDates`), so days can be counted from the start.
* **Tooltips:** each chart carries its values in `data-values`, its first
  day in `data-start`, and its scale in `data-max`. A script at the end of the
  page works out which day the pointer is over. Charts with the same
  `data-group` all show that day. It has to come after every
  chart, or it won't find the ones below it. There's no tooltip without
  JavaScript.
* **Colors:** humans, feeds, and bots use colors that were checked together
  for color blindness and contrast on the light and dark backgrounds, so
  change them together. Page views and delivery use a neutral gray. Charts have the
  `chart_svg` class so that dark mode's SVG inversion skips them.
