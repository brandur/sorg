+++
hook = "I don't think the most widely known DB rankings site is trustworthy, so I made an alternative with more transparent scoring."
published_at = 2026-12-10T08:04:10-05:00
title = "I built an alternative DB ranking"
+++

On a semi-regular basis I find myself wanting to get a rough idea of database popularity. I was recently considering whether it was worth implementing MySQL support for River and wondered: MySQL has been huge, but is it gaining or declining? Is it still big enough to be worth maintaining a driver for?

If you type "db rankings" or a similar phrase into Google, it'll show you <a href="https://db-engines.com/en/ranking" rel="nofollow">DB-Engines</a>, a rankings list that's been in operation over a decade. But if you were to visit said site knowing a few things about modern databases, you'd notice some oddities:

* According to DB-Engines, Oracle is far and away the most popular database in the world, scoring 30% higher than MySQL, which is #2.

* SQLite, well known for being the most widely installed database on Earth, ranks #11, behind Apache Cassandra and _IBM Db2_. You could find industry veterans with a decade of experience who've never even _heard_ of Db2.

* Postgres, which for years has been capturing a greater share of attention and new production deployments than just about any other database, ranks below Microsoft SQL Server at #4.

Their scoring system is opaque. If you click into their "method" section, they tell you a few things about how it ostensibly works, but that leads to more questions:

* They say they use Google Trends, but if you plug these terms into Google Trends yourself, you get what's more or less a completely inverted order compared to what DB-Engines shows.

* They talk about using Stack Overflow. In 2026, Stack Overflow is [functionally a dead website](https://blog.pragmaticengineer.com/stack-overflow-is-almost-dead/).

* They claim to check relevance on social networks like Twitter/X, but once again, their results don't seem reproducible.

I don't think DB-Engines is reflective of reality. I'm not sure if it's bad methodology or something else, but the fact that Oracle not only ranks #1 but has _always_ ranked #1 I find a little suspicious (and again, #1 by a wide margin).

## Launching db-rankings (#db-rankings)

There's not much use complaining about someone else's website, so rather than dwell on it, I put together an alternate: [db-rankings.brandur.org](https://db-rankings.brandur.org).

The idea is the same: use proxies for popularity from a variety of sources and build them into an aggregate score to get approximate relative rankings. It's an imprecise science by definition, but I'm starting with a rough set of inputs that seem to produce reasonable results, and will iterate on them to fix problems or add new data sources.

The top rankings fall in line with what you'd intuitively expect: the leading slate is Postgres, Redis, SQLite, and MySQL, respectively, with Postgres at #1 by a good distance. An argument could be made that SQLite should be #1 because it's most widely deployed, but those deployments tend to be single projects deployed tens of millions of times. It's more fitting to have #1 be a database with a broad user base, widespread installation across projects and companies, and sustained interest.

[![Database rankings for November 2026, with Postgres first, followed by Redis, SQLite, and MySQL.](/assets/images/fragments/db-rankings/rankings.png)](https://db-rankings.brandur.org)

I have my own biases, of course, but I've tried to keep the results as dispassionate as possible. MongoDB sits high on the list at #6. Do you need more evidence of good faith than that??

Databases like Db2 are exactly where you'd expect to find them: not present (they have no real-world usage to speak of). Oracle is there, but way down at #17, which, even if not precisely correct, is much closer to the truth.

New data is pulled in by a cron job daily, and once a month an AI-based workflow runs against the project to check that source data still looks reasonable, assess whether the weighting should be reevaluated, add any interesting new databases to the list, and prune existing ones that drop below a kill threshold.

[Take a look](https://db-rankings.brandur.org) and let me know what you think.
