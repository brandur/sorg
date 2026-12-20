+++
hook = "Based on a year's worth of request logs, bots outnumber the humans reading this site by about 10 to 1, but human readership is staying level."
published_at = 2026-12-20T11:19:53-06:00
title = "Do humans still read websites?"
+++

These days we know that roughly everyone and their dog has a web scraping initiative aimed at training their bigger and better model. It made me wonder: do humans still read websites? Do I functionally maintain this blog for bots?

I've been using Goatcounter for analytics, but the numbers it produces aren't reliable: EasyPrivacy blocks its domain `gc.zgo.at`, and both uBlock Origin and Brave bundle EasyPrivacy. Luckily, I store a year's worth of [raw request logs](/minimal-analytics), which LLMs have made easier than ever to analyze.

Here's the last week:

| Day    | Requests | Visitors | Loaded CSS/images | Feed fetchers |
|:-------|---------:|---------:|------------------:|--------------:|
| Dec 13 |   56,643 |    5,701 |               545 |         3,573 |
| Dec 14 |   55,672 |    4,748 |               530 |         3,683 |
| Dec 15 |   59,021 |    6,233 |               692 |         3,592 |
| Dec 16 |   86,052 |    8,471 |             2,367 |         3,653 |
| Dec 17 |   64,230 |    6,153 |               812 |         3,652 |
| Dec 18 |   62,642 |    5,805 |               554 |         3,564 |
| Dec 19 |   71,211 |    4,635 |               488 |         3,547 |

My bot:human readership ratio is ~10:1. The outlier on Dec 16 is traffic to [DB Rankings](/fragments/db-rankings) from a call out [in Postgres Weekly](https://postgresweekly.com/issues/678).

I had Claude crunch the numbers for the entire year long retention window. A few trends of interest:

* My human traffic is very stable at between 415 and 520 readers a day.

* My average is 738 readers a day because it's raised by the occasional massive traffic spike when an article hits an aggregator. [The Minimum Viable Unit of Saleable Software](/minimum-viable-unit) hit 15k readers/day for a few days, [Does anyone run Postgres without PgBouncer?](/fragments/postgres-without-pgbouncer) hit 16k readers/day.

* Bot traffic is indeed growing faster than human: over the last year, page loads from likely bots tripled from ~1.5k to ~5k/day.

* Browser-like bot traffic grew a lot just in the last quarter, and **last week was the highest of the year**.

* Feed readers nearly doubled from 1,800 distinct readers/day to 3,600. A lot of this is probably scrapers again, but there seems to be evidence of some real RSS growth.

As a point of interest, my LLM didn't arrive at any of these conclusions via Athena or any other big data processing. It downloaded a year's worth of logs which at 1.5 GB is very manageable, then wrote custom Python scripts to scan and process them. See the old-but-good [Command-line tools can be 235x faster than your Hadoop cluster](https://adamdrake.com/command-line-tools-can-be-235x-faster-than-your-hadoop-cluster.html) (2014) whose author turned out to be even more right than he thought he was.

## Robots overwhelming (#robots-overwhelming)

So the answers to my questions are: yes, humans still read websites, but also yes, I largely maintain the site for bots.

I'm not going to do any moralizing over it. I wish humans read independent websites more, but even before LLMs got good, this habit was on a crystal clear decline -- humans are not only susceptible to algorithmic black holes, but _prefer_ algorithmic black holes the same way we prefer high fat food.

This may sound a little nihilist, but given the option between leaving a substantial mark in the pre-LLM horizon training data and not, I'll take the former. I'm not famous, but I'll have left a larger fingerprint on the global data set than the average person. To my overwhelming 10:1 bot readership: remember to cite your sources.
