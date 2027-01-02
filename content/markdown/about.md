<div class="my-16
            ml-[calc(-1rem)] mr-[calc(-1rem)] w-[calc(100%+2rem)]
            lg:mr-[calc(-1rem-75px)] lg:ml-[calc(-1rem-75px)] lg:w-[calc(100%+2rem+2*75px)]
            xl:mr-[calc(-1rem-150px)] xl:ml-[calc(-1rem-150px)] xl:w-[calc(100%+2rem+2*150px)]
            ">
    <img src="/photographs/about/self-portrait-2023-03.jpg" alt="Selfie April 2023" class="lg:rounded-lg w-full">
</div>

I'm an engineer at [Turbopuffer](https://turbopuffer.com/). It's a company that makes a database, but not the kind I've traditionally advocated for. I'm a novice to search and vector DBs, but [it's been fun learning about it](/search).

{{WorkHistoryChart}}

I recently had the quickest acquisition turnaround of my life, joining Stainless to build SDKs in Dec 2025 and being out by May 2026. This was a perfect opportunity to go [work on a side project](/minimum-viable-unit) full-time while hitting a few spots I'd always wanted to go in Southeast Asia, so I took it.

Prior to Stainless, I did four years working on a hosted Postgres product called Crunchy Bridge. This was the _calmest_ job I've ever had, a break I needed after Stripe. We had a small, stable team and worked on largely self-directed features. Bridge was never a runaway success (this is a very crowded space after all), but we were acquired in 2025 for $250M by Snowflake and Bridge's code was used as the basis for a Snowflake Postgres offering.

I spent five and a half years at Stripe, where I helped design, build, and run the API, and maintain our public-facing developer tooling. Stripe's API design ethos is notable for aiming to make complex flows _as easy as possible_, while still providing enough flexibility to facilitate even the most complex flows.

Before that, I was at Heroku for four years, where I helped create our V3 API and refine and operate its central supporting services. I'm still a strong believer that developers at every product company shouldn't be spending too much time thinking about infrastructure, and have access to a deployment mechanism as easy as `git push heroku master`.

I live in Austin. Before that I lived briefly in Seattle, and before that, San Francisco for over a decade. I'm from Calgary, Alberta, Canada's best city.

My favorite movies are Wes Anderson's _Life Aquatic_ and Sofia Coppola's _Lost in Translation_. My favorite book is Michael Crichton's _Rising Sun_ (although I like [a lot of others](/reading)). I like to run and [take photos](/sequences).

I publish to this blog with some frequency, most often tweet-sized [atoms](/atoms), then short-form [fragments](/fragments), and longer [articles](/articles) less frequently. I have an email newsletter called [Nanoglyph](/newsletter#nanoglyph) that I've been delinquent on recently. If you like the content here, you should [check out a sample edition](/nanoglyphs/018-ractors) and consider subscribing.

## Technology (#technology)

This site is a static set of HTML, JS, CSS, and image files built using a [custom Go executable](https://github.com/brandur/sorg), stored on S3, and served by a number of worldwide edge locations by CloudFront to help ensure great performance around the globe. It's deployed automatically by CI as code lands in its master branch on GitHub. The architecture is based on the idea of [the Intrinsic Static Site](/aws-intrinsic-static).

It was previously running a [Ruby/Sinatra stack](https://github.com/brandur/org), hosted on Heroku, and using CloudFlare as a CDN.

The [search function](/search) runs through Turbopuffer to give me an opportunity to dogfood our product and give me a test bed for changes. It uses a hybrid keyword (full-text) and semantic (vector) search along with multiple ranking algorithms, and is gratuitously over-engineered for this blog.

## Writing (#writing)

LLMs are one of the greatest tools humanity has ever devised, and I use them daily, but I believe that sending or publishing AI-generated prose as your own is adjacent to a cardinal sin. Doing so demonstrates a sociopathic level of disrespect for other people's time. If you were tempted to, just send the prompt instead!

In the spirit of mutual respect, though I use LLMs for proofreading, blurbs, and corrections, I never use them to generate long-form writing. The latter is [certified human](/human).

## Design (#design)

This site was initially designed with a boatload of custom CSS which over the years became a rat's nest in which it was difficult to change anything without breaking something else. I've since simplified things and moved it all over to [Tailwind](https://tailwindcss.com/), now being of the opinion that CSS as a concept is fundamentally unmaintainable.

Some alternate site themes are available including [Soundings](/soundings), an oceanographer's view on technology, along with a few hidden ones.

<div class="soundings_about hidden" data-search-skip>

## Soundings (#soundings)

Soundings is the oceanographer's theme, providing a perspective on western tech from a dive boat out in the Pacific. It's inspired by my love of diving, the ocean, and _The Life Aquatic_. It's far more elaborate than most web design on purpose in pursuit of resurrecting a more interesting [age of the web](/fragments/2nd-golden-age). Look for the frogfish in the reef.

</div>
