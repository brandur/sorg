+++
hook = "I'd put off flattening this site's dependencies for years. Claude cut them from 41 to 16 in ten minutes, and a dozen other chores were done the same morning. Tech debt is no longer intractable."
published_at = 2026-12-23T16:38:31-06:00
title = "Ten years of tech debt before noon"
+++

For the last two decades, I thought of the problem of tech debt in software as more or less intractable. We could talk about it or take the occasional stab at burning some down, but the rate of accumulation would always win out.

Yet another sea change over the last year is that this fundamental rule of the computing universe is no longer true. LLMs will cut through tech debt like a hot knife through butter.

I spent some time this morning doing cleanup on [sorg](https://github.com/brandur/sorg), the <abbr title="Not Invented Here">NIH</abbr> static site generator that renders this blog. Its first commit is from over ten years ago in April 2016 and suffice to say it's grown a few unsightly protrusions since.

A targeted task I sent its way was one that I've wanted to do for years but never found the time for: flatten the dependency stack. The project's built up a concerning number of them, and so many could be replaced by built-ins that've become part of Go over in the interim (e.g. Logrus → slog), or vendored in case of pure triviality (e.g. Mailgun).

Claude blasted through this project I'd been putting off for years in 10 minutes. Total dep reduction 41 → 16.

<figure>
    <a href="/photographs/fragments/ten-years-before-noon/go-mod@2x.png"><img src="/photographs{{DownloadedImage "/fragments/ten-years-before-noon/go-mod" "https://www.dropbox.com/scl/fi/9l5ftgmyhg8mwa4gvlh7d/sorg-go-mod-start-of-day.png?rlkey=gizfb280f7vutr2w7qlrtnn82&dl=1" 650 "uncropped"}}" alt="sorg's go.mod at the start of the day versus now." loading="lazy"></a>
    <figcaption>sorg's go.mod at the start of the day versus now.</figcaption>
</figure>

My list had a dozen other things on it, all of which were done before noon. A Blackfriday → Goldmark migration that would've left tail bugs I'd be fixing for months if I'd done it myself. A Tailwind upgrade that would've taken two weeks. Ten years of tech debt gone in one morning.

There's no excuse anymore -- you can now fix _all_ your tech debt. The thing that could never happen has happened. Software has become sustainable.
