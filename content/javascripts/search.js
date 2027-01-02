/**
 * Search for brandur.org, backed by the search API in internal/search (a
 * Lambda behind CloudFront at /api/*, which queries Turbopuffer).
 *
 * Drives two UIs:
 *
 *   - A Cmd+K / Ctrl+K popup available on every page (views/_search.tmpl.html).
 *   - The full search page at /search (pages/search.tmpl.html), with facets
 *     and a look at how Turbopuffer found and ranked each result.
 *
 * Results update as you type using fast hybrid search (keyword + semantic
 * fused by RRF). Pressing enter on the page, or Cmd+Enter in the popup, reruns
 * the search with a reranking model.
 *
 * Tailwind scans this file for class names (see tailwind.config.js), so
 * classes must appear as complete string literals.
 */
(function () {
    'use strict';

    var DEBOUNCE_MS = 120;

    var TYPES = {
        article:   { label: 'Article',   plural: 'Articles',   dot: 'bg-amber-500' },
        fragment:  { label: 'Fragment',  plural: 'Fragments',  dot: 'bg-sky-500' },
        atom:      { label: 'Atom',      plural: 'Atoms',      dot: 'bg-emerald-500' },
        nanoglyph: { label: 'Nanoglyph', plural: 'Nanoglyphs', dot: 'bg-violet-500' },
        passage:   { label: 'Passages',  plural: 'Passages',   dot: 'bg-rose-500' },
        sequence:  { label: 'Sequence',  plural: 'Sequences',  dot: 'bg-orange-500' },
        page:      { label: 'Page',      plural: 'Pages',      dot: 'bg-slate-500' }
    };
    var TYPE_ORDER = ['article', 'fragment', 'atom', 'nanoglyph', 'passage', 'sequence', 'page'];

    var EXAMPLES = ['postgres job queues', 'parallel testing', 'idempotency', 'the john muir'];

    var IS_MAC = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

    var modalRoot = document.getElementById('search_modal');
    if (!modalRoot) return;
    var API_URL = (modalRoot.getAttribute('data-api-url') || '/api').replace(/\/$/, '');

    // In production, the API is on the same origin, behind CloudFront and
    // running on Lambda. In development, it's a local server.
    var API_PROD = API_URL.charAt(0) === '/';
    var API_HOST = API_PROD ? 'Lambda' : 'local server';

    //////////////////////////////////////////////////////////////////////////
    // Helpers
    //////////////////////////////////////////////////////////////////////////

    // h builds a DOM element. Text is always set via text nodes rather than
    // innerHTML so result content can't inject markup.
    function h(tag, attrs, children) {
        var el = document.createElement(tag);
        if (attrs) {
            Object.keys(attrs).forEach(function (key) {
                var val = attrs[key];
                if (val === null || val === undefined || val === false) return;
                if (key === 'class') el.className = val;
                else if (key.indexOf('on') === 0) el.addEventListener(key.slice(2), val);
                else el.setAttribute(key, val === true ? '' : val);
            });
        }
        (children || []).forEach(function (child) {
            if (child === null || child === undefined || child === false) return;
            el.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
        });
        return el;
    }

    function clear(el) {
        while (el.firstChild) el.removeChild(el.firstChild);
    }

    function formatDate(iso, short) {
        var d = new Date(iso);
        if (isNaN(d)) return '';
        return d.toLocaleDateString('en-US', short
            ? { year: 'numeric', month: 'short', timeZone: 'UTC' }
            : { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
    }

    function ms(n) {
        if (n === undefined || n === null) return '–';
        return (n < 10 ? Math.round(n * 10) / 10 : Math.round(n)) + ' ms';
    }

    function typeInfo(type) {
        return TYPES[type] || { label: type, plural: type, dot: 'bg-slate-400' };
    }

    //////////////////////////////////////////////////////////////////////////
    // Term tooltips
    //////////////////////////////////////////////////////////////////////////

    // TERMS are short definitions for jargon shown in search results and
    // stats, and in the "What is this?" section on /search
    // (pages/search.tmpl.html), shown in a tooltip when a term is hovered.
    // Keep them in sync with that section.
    var TERMS = {
        hybrid: ['Hybrid search', 'A combination of keyword search, which matches the exact words you typed, and semantic search, which matches by meaning, plus typo-tolerant fuzzy matching on titles. All run at once, and their rankings are combined into one list with RRF.'],
        keyword: ['Keyword', 'Matches the words you typed. “#1” is this result’s rank in keyword search, and the number in parentheses is its BM25 score (higher is better).'],
        bm25: ['bm25 · keyword rank', 'This result’s rank in keyword search, which matches the words you typed and scores them with BM25, the standard full-text ranking function.'],
        semantic: ['Semantic', 'Matches by meaning, comparing embedding vectors. “#1” is this result’s rank in semantic search, and the number is cosine distance (lower is closer; under ~0.65 is a strong match, over ~0.8 weak).'],
        vec: ['vec · semantic rank', 'This result’s rank in semantic (vector) search, which matches by meaning using embeddings.'],
        fuzzy: ['Fuzzy', 'Typo-tolerant title matching, for short queries. “#1” is this result’s rank in it.'],
        recency: ['Recency', 'A boost for newer content: 1.0 today, 0.5 at three years old, toward 0 after. Added to the keyword score.'],
        sections: ['Sections', 'How many of this result’s chunks matched. Content is indexed in sections of up to ~2,000 characters, merged back into one result.'],
        rrf: ['RRF', 'Reciprocal rank fusion: each signal gives a result weight ÷ (k + rank), and the score is the sum. Computed in our AWS Lambda function from the signals’ ranks. When only a few documents contain the words you typed, they’re listed first.'],
        similarity: ['Similarity', 'Only semantic search ran (the query was all common words), so the score is 1 − cosine distance instead of RRF.'],
        rerank: ['Rerank', 'This result’s relevance score from zerank-2, a model that reads the query and each result together. Higher is better.'],
        zerank: ['zerank-2', 'ZeroEntropy’s reranking model. It reads the query and each result together, catching nuance embeddings miss, but is too slow to run over the whole index, so it only reranks the top candidates.'],
        search: ['Search', 'Turbopuffer’s time for the request that produced the results, including embedding the query. While typing, it’s the only request; after ↵, it includes running the reranking model, usually split across two requests in parallel, in which case it’s the slower one.'],
        signals: ['Signals', 'The keyword, semantic, and fuzzy searches, run unfused so each result’s rank in each is known. While typing, they’re fused in our AWS Lambda function; after ↵, they run alongside the reranked search.'],
        facets: ['Facets', 'Counts of keyword matches by type and year, which power the filter pills. They come back in the same Turbopuffer request as the signals.'],
        fusion: ['Fusion', 'Combining the signals’ rankings into one with RRF. It runs in our AWS Lambda function after Turbopuffer returns, which lets one Turbopuffer request return the signals and facets together.'],
        cache: ['Hot / warm / cold', 'How much data came from Turbopuffer’s SSD and memory cache versus object storage (slower). Warm is a mix.'],
        roundtrip: ['Round trip', 'Time measured by your browser, including the hop to our AWS Lambda function (a small Go program that sends your search to Turbopuffer and combines the results) and its own round trip to Turbopuffer. Repeat searches within 5 minutes are cached by your browser or CloudFront, and skip the Lambda function entirely. On the search page, pausing while typing starts the rerank in the background, so it’s often ready by the time you press ↵.'],
        nemotron: ['Nemotron 3.5 8B', 'NVIDIA’s embedding model, which turns text into vectors that capture its meaning. Turbopuffer runs it on each chunk when indexing and on each query. Large for its kind, at 8 billion parameters.'],
        index: ['Index', 'Chunks in the Turbopuffer namespace: content split into sections of up to ~2,000 characters, each with a 1,024-dimension Nemotron embedding.'],
        embedding: ['Embedding', 'A list of numbers (a vector) that a model produces from a piece of text, placed so that text with similar meaning ends up pointing in a similar direction.'],
        cosine: ['Cosine distance', 'How far apart two vectors point, ignoring their length: 1 − the cosine of the angle between them. 0 is the same direction, 1 is unrelated, and 2 is opposite.'],
        lambda: ['Lambda function', 'A small program run on demand by AWS Lambda, with no server to manage. Ours is written in Go. It keeps the Turbopuffer API key out of your browser, sends your search to Turbopuffer, and combines the results.'],
        cloudfront: ['CloudFront', 'Amazon’s CDN, which serves this site from locations near you. It also caches search responses, so a repeat search within 5 minutes doesn’t reach the Lambda function.'],
        blobstore: ['Blob store', 'Object storage like Amazon S3, where Turbopuffer keeps all its data. Cheap and durable, but much slower to read from than SSD or memory.'],
        parameters: ['Parameters', 'The numbers a model learns in training. More parameters generally make a model more capable, but slower and costlier to run.'],
        openweight: ['Open weight', 'The model’s trained parameters are published, so anyone can download and run it themselves.'],
        context: ['Context', 'How much text a model can read at once, measured in tokens (pieces of words, about 4 characters each in English). 32k tokens is roughly 120,000 characters.']
    };

    var TERM_CLASS = 'cursor-help underline decoration-slate-400/60 decoration-dotted underline-offset-[3px] dark:decoration-night-500/70';

    // term wraps content in an element that shows a definition from TERMS on
    // hover. Pass a class to replace the default dotted underline.
    function term(key, children, cls) {
        return h('span', { 'data-term': key, class: cls === undefined ? TERM_CLASS : cls }, Array.isArray(children) ? children : [children]);
    }

    // A single tooltip element is shared by all terms. It's positioned with
    // fixed coordinates so it works the same on the page and in the popup.
    var tooltipEl = null;
    var tooltipTarget = null;

    function showTooltip(target) {
        var def = TERMS[target.getAttribute('data-term')];
        if (!def) return;
        if (!tooltipEl) {
            tooltipEl = h('div', {
                id: 'search_tooltip',
                role: 'tooltip',
                class: 'pointer-events-none fixed z-[60] max-w-[17rem] rounded-md bg-slate-900 px-3 py-2 font-sans text-xs normal-case leading-snug tracking-normal text-slate-200 shadow-lg dark:bg-night-100 dark:text-night-700'
            });
            document.body.appendChild(tooltipEl);
        }
        clear(tooltipEl);
        tooltipEl.appendChild(h('div', { class: 'mb-0.5 font-semibold text-white dark:text-night-900' }, [def[0]]));
        tooltipEl.appendChild(h('div', {}, [def[1]]));
        tooltipEl.classList.remove('hidden');
        tooltipTarget = target;
        target.setAttribute('aria-describedby', 'search_tooltip');

        // Below the term, centered on it, kept inside the viewport and
        // flipped above the term if there's no room below.
        var r = target.getBoundingClientRect();
        var w = tooltipEl.offsetWidth, th = tooltipEl.offsetHeight, gap = 6, margin = 8;
        var left = Math.min(Math.max(r.left + r.width / 2 - w / 2, margin), window.innerWidth - w - margin);
        var top = r.bottom + gap;
        if (top + th > window.innerHeight - margin) top = Math.max(margin, r.top - gap - th);
        tooltipEl.style.left = left + 'px';
        tooltipEl.style.top = top + 'px';
    }

    function hideTooltip() {
        if (!tooltipEl || !tooltipTarget) return;
        tooltipEl.classList.add('hidden');
        tooltipTarget.removeAttribute('aria-describedby');
        tooltipTarget = null;
    }

    document.addEventListener('mouseover', function (e) {
        var target = e.target.closest ? e.target.closest('[data-term]') : null;
        if (target === tooltipTarget) return;
        if (target) showTooltip(target);
        else hideTooltip();
    });
    // Content under a tooltip can move or be replaced (scrolling, new results
    // while typing, closing the popup), so hide it rather than leave it
    // pointing at nothing.
    window.addEventListener('scroll', hideTooltip, true);
    window.addEventListener('resize', hideTooltip);
    document.addEventListener('keydown', hideTooltip);

    function typeDot(type) {
        return h('span', { class: 'inline-block h-2 w-2 shrink-0 rounded-full ' + typeInfo(type).dot, 'aria-hidden': 'true' });
    }

    // Renders snippet text with match ranges wrapped in <mark> and code ranges
    // wrapped in <code>. Both are UTF-16 offsets, which is what JavaScript
    // strings index by.
    function snippetNodes(snippet) {
        if (!snippet) return [];
        var text = snippet.text;
        var matches = (snippet.match_ranges || []).slice().sort(function (a, b) { return a[0] - b[0]; });

        // Renders text[from, to) with the parts of matches inside it marked.
        // A match that crosses a code boundary is split in two.
        function marked(from, to) {
            var nodes = [];
            var pos = from;
            matches.forEach(function (r) {
                var start = Math.max(r[0], pos), end = Math.min(r[1], to);
                if (start >= end) return;
                if (start > pos) nodes.push(text.slice(pos, start));
                nodes.push(h('mark', { class: 'rounded-[3px] bg-amber-200/80 px-[1px] text-inherit dark:bg-amber-300/25 dark:text-amber-50' }, [text.slice(start, end)]));
                pos = end;
            });
            if (pos < to) nodes.push(text.slice(pos, to));
            return nodes;
        }

        var nodes = [];
        var pos = 0;
        (snippet.code_ranges || []).slice().sort(function (a, b) { return a[0] - b[0]; }).forEach(function (r) {
            if (r[0] < pos) return;
            if (r[0] > pos) nodes = nodes.concat(marked(pos, r[0]));
            nodes.push(h('code', { class: 'font-mono text-[0.8em] tracking-tight' }, marked(r[0], r[1])));
            pos = r[1];
        });
        if (pos < text.length) nodes = nodes.concat(marked(pos, text.length));
        return nodes;
    }

    // Images that fail to load (e.g. images not yet synced in development)
    // are removed rather than shown broken.
    function image(src, cls) {
        return h('img', {
            src: src, alt: '', loading: 'lazy', decoding: 'async', class: cls,
            onerror: function () { if (this.parentNode) this.parentNode.removeChild(this); }
        });
    }

    // signalParts describes how a result was found: its rank in each of the
    // search's signals (BM25 keyword, vector semantic, fuzzy title).
    function signalParts(result) {
        var ranks = (result.xray && result.xray.ranks) || {};
        var parts = [];
        if (ranks.keyword) parts.push(['keyword', '#' + ranks.keyword]);
        if (ranks.semantic) parts.push(['semantic', '#' + ranks.semantic]);
        if (ranks.fuzzy) parts.push(['fuzzy', '#' + ranks.fuzzy]);
        return parts;
    }

    // statsGrid summarizes what Turbopuffer did for a search: query time
    // (with cache state, embedding, and reranking), the parallel signals
    // request, round trip, and index size. Styled after the site's editorial
    // look rather than a dashboard: small-caps labels and serif figures. The
    // compact variant is for the Cmd+K popup.
    // timingRequests lists the Turbopuffer requests a search made, the first
    // being the one that produced results. Responses from before the API
    // itemized requests (which CloudFront may still have cached) instead
    // have a timing for each of search, signals, and facets, each from its
    // own request.
    function timingRequests(resp) {
        var t = resp.timing;
        if (t.requests) return t.requests;
        var reqs = [
            Object.assign({ name: 'search', returns: ['results'] }, t.search),
            Object.assign({ name: 'signals', returns: ['ranks'] }, t.signals)
        ];
        if (t.facets) reqs.push(Object.assign({ name: 'facets', returns: ['facets'] }, t.facets));
        return reqs;
    }

    // fusionOf says how results were ranked: 'rrf', 'rerank', or 'none' (a
    // single signal), working out older responses from the request sent.
    function fusionOf(resp) {
        if (resp.fusion) return resp.fusion;
        if (resp.mode === 'rerank') return 'rerank';
        return resp.request && resp.request.rerank_by ? 'rrf' : 'none';
    }

    // msFine formats a duration that might be well under a millisecond.
    function msFine(n) {
        return typeof n === 'number' && n < 1 ? n.toFixed(2) + ' ms' : ms(n);
    }

    // resultsRequest combines the requests that produced results into one
    // for display. A rerank can be split across parallel requests, so
    // timings are of the slowest, and `parallel` says how many there were.
    function resultsRequest(reqs) {
        if (reqs.length === 1) return reqs[0];
        function slowest(key) {
            return Math.max.apply(null, reqs.map(function (r) { return r[key] || 0; }));
        }
        return Object.assign({}, reqs[0], {
            server_total_ms: slowest('server_total_ms'),
            query_execution_ms: slowest('query_execution_ms'),
            embedding_ms: slowest('embedding_ms'),
            reranking_ms: slowest('reranking_ms'),
            parallel: reqs.length
        });
    }

    function statsGrid(resp, compact) {
        var reqs = timingRequests(resp);
        var resultReqs = reqs.filter(function (r) { return (r.returns || []).indexOf('results') !== -1; });
        if (!resultReqs.length) resultReqs = reqs.slice(0, 1);
        var s = resultsRequest(resultReqs);
        var others = reqs.filter(function (r) { return resultReqs.indexOf(r) === -1; });

        function stat(label, value, detail) {
            return h('div', { class: 'flex flex-col justify-center text-center ' + (compact ? 'px-3 py-2.5 sm:px-5 sm:py-4' : 'px-4 py-3.5 md:px-9 md:py-9') }, [
                h('div', { class: (compact ? 'text-[9px]' : 'text-[10px]') + ' font-sans font-semibold uppercase tracking-[0.12em] text-slate-500 dark:text-night-400' }, [label]),
                h('div', { class: (compact ? 'mt-0.5 text-lg' : 'mt-1 text-[1.7rem]') + ' font-serif leading-tight tabular-nums text-proseLinks dark:text-proseInvertLinks' }, [value]),
                detail ? h('div', { class: (compact ? 'text-xs leading-snug' : 'mt-0.5 text-sm') + ' font-serif italic text-slate-500 dark:text-night-400' }, [detail]) : null
            ]);
        }

        // Turbopuffer's cache_temperature summarizes the cache hit ratio. Its
        // cache is memory and NVMe SSD in front of object storage.
        var cacheSource = { hot: 'SSD/RAM', warm: 'partly object store', cold: 'object store' }[s.cache_temperature];
        // Cache on one line, model timings on the next, so the detail breaks at
        // a natural point rather than wherever the box runs out of width.
        var timings = [];
        if (s.embedding_ms) timings.push(ms(s.embedding_ms) + (compact ? ' embed' : ' embedding'));
        if (s.reranking_ms) timings.push(ms(s.reranking_ms) + ' rerank');
        if (s.parallel) timings.push(s.parallel + ' in parallel');
        var searchDetail = h('span', {}, [
            h('span', { class: 'block' }, [term('cache', s.cache_temperature + ' cache'), cacheSource ? ' (' + cacheSource + ')' : '']),
            timings.length ? h('span', { class: 'block' }, [timings.join(', ')]) : null
        ]);

        // The second box shows any requests made alongside the one that
        // produced results (signals and facets when reranking). While typing,
        // there's just one request, and results are fused in the search API,
        // so it shows that instead.
        var secondLabel, secondValue, secondDetail;
        if (others.length) {
            var returns = [].concat.apply([], others.map(function (r) { return r.returns || []; }));
            var hasFacets = returns.indexOf('facets') !== -1;
            secondLabel = hasFacets
                ? h('span', {}, [term('signals', 'Signals'), ' / ', term('facets', 'facets')])
                : term('signals', 'Signals');
            secondValue = h('span', {}, others.map(function (r, i) {
                var value = ms(r.server_total_ms);
                return i < others.length - 1
                    ? h('span', {}, [value.replace(' ms', ''), h('span', { class: 'px-1 text-slate-300 dark:text-night-600' }, ['/'])])
                    : value;
            }));
            // What the requests returned, in the same order as the values,
            // then how they relate to the main search.
            secondDetail = h('span', {}, [
                h('span', { class: 'block' }, [others.length > 1 ? 'ranks / counts' : hasFacets ? 'ranks + counts' : 'ranks']),
                h('span', { class: 'block' }, [compact ? 'in parallel' : 'parallel to search'])
            ]);
        } else {
            // Turbopuffer only times the request as a whole, but its query
            // execution time includes embedding the query, so what's left is
            // the time spent running the signal and facet subqueries. Fusing
            // them happens afterwards, in the search API.
            var hasFacets = (s.returns || []).indexOf('facets') !== -1;
            var execMS = typeof s.query_execution_ms === 'number' ? s.query_execution_ms : s.server_total_ms;
            secondLabel = hasFacets
                ? h('span', {}, [term('signals', 'Signals'), ' / ', term('facets', 'facets')])
                : term('signals', 'Signals');
            secondValue = ms(Math.max(0, execMS - (s.embedding_ms || 0)));
            secondDetail = h('span', {}, [
                h('span', { class: 'block' }, ['in one API request']),
                h('span', { class: 'block' }, fusionOf(resp) === 'none'
                    ? ['one signal, unfused']
                    : ['+ ', msFine(resp.timing.fusion_ms), ' ', term('fusion', compact ? 'RRF' : 'RRF fusion')])
            ]);
        }

        // The search API's longest round trip to Turbopuffer, network
        // included, when it reports one.
        var roundTrips = reqs.map(function (r) { return r.round_trip_ms; }).filter(function (n) { return typeof n === 'number'; });
        var roundTripDetail;
        if (resp.prefetched) {
            // Reranked in the background while typing paused, and shown from
            // there when enter was pressed.
            var readyMS = resp.prefetched.readyMS;
            roundTripDetail = h('span', {}, [
                h('span', { class: 'block' }, [compact ? 'in background' : 'ran as you typed']),
                h('span', { class: 'block' }, [readyMS < 1 ? (compact ? 'ready on ↵' : 'ready instantly on ↵') : 'ready ' + ms(readyMS) + ' after ↵'])
            ]);
        } else if (resp.cachedBy) {
            // Served from a cache, so the search API wasn't involved, and all
            // its timings are from when the search first ran.
            var cacheName = resp.cachedBy === 'browser' ? 'browser' : resp.cachedBy === 'cloudfront' ? 'CloudFront' : null;
            roundTripDetail = h('span', {}, [
                h('span', { class: 'block' }, [cacheName ? 'from ' + cacheName + ' cache' : 'from cache']),
                h('span', { class: 'block' }, [(compact ? 'initially took ' : 'search initially took ') + ms(resp.timing.total_ms)])
            ]);
        } else {
            roundTripDetail = h('span', {}, [
                h('span', { class: 'block' }, [ms(resp.timing.total_ms) + ' in ' + API_HOST]),
                roundTrips.length ? h('span', { class: 'block' }, [ms(Math.max.apply(null, roundTrips)) + (compact ? ' Turbopuffer' : ' to Turbopuffer')]) : null
            ]);
        }

        return h('div', {
            class: compact
                // Cells carry the vertical padding so dividers run the full
                // height, meeting the rules above and below the grid.
                ? 'grid grid-cols-2 py-1.5 sm:grid-cols-4 sm:divide-x sm:divide-slate-200 sm:py-0 dark:sm:divide-night-700/80'
                : 'grid grid-cols-2 py-2.5 md:grid-cols-4 md:divide-x md:divide-slate-300 md:py-0 dark:md:divide-night-700'
        }, [
            stat(term('search', 'Search'), ms(s.server_total_ms), searchDetail),
            stat(secondLabel, secondValue, secondDetail),
            stat(term('roundtrip', 'Round trip'), ms(resp.clientMS), roundTripDetail),
            stat(term('index', 'Index'), (s.approx_namespace_size || 0).toLocaleString(), compact ? 'chunks' : h('span', {}, ['chunks, 1,024-dim ', term('nemotron', 'Nemotron'), ' vectors']))
        ]);
    }

    //////////////////////////////////////////////////////////////////////////
    // Trace waterfall
    //////////////////////////////////////////////////////////////////////////

    var TRACE_COLORS = {
        total: 'bg-slate-400 dark:bg-night-500',
        network: 'bg-sky-500',
        tpuf: 'bg-amber-500',
        code: 'bg-emerald-500',
        browser: 'bg-violet-500'
    };

    var TRACE_LEGEND = [
        ['network', 'network'],
        ['tpuf', 'Turbopuffer'],
        ['code', 'our code'],
        ['browser', 'browser']
    ];

    function traceMS(n) {
        if (n < 0.1) return '<0.1 ms';
        return (n < 10 ? Math.round(n * 10) / 10 : Math.round(n)) + ' ms';
    }

    // traceRows lays out a response's phases on one timeline, in milliseconds
    // since the browser started the request. Where only a round trip is
    // known, each direction is estimated as half of what's left after the
    // time spent at the other end, and marked as an estimate.
    function traceRows(resp) {
        var b = resp.browser;
        if (!b || !resp.timing) return null;
        var t0 = b.started;
        var rows = [];

        function row(label, depth, kind, start, dur, opts) {
            if (!(dur >= 0)) return;
            opts = opts || {};
            rows.push({ label: label, depth: depth, kind: kind, start: Math.max(0, start), dur: dur, note: opts.note, est: opts.est, title: opts.title });
        }

        var end = (b.painted || b.rendered || b.parsed) - t0;
        row(resp.mode === 'rerank' ? 'reranked search' : 'search', 0, 'total', 0, end,
            { note: resp.prefetched ? 'in the background' : null });

        // The browser's own view of the request, if resource timing has it.
        var e = b.entry;
        var reqStart = 0;
        var firstByte = b.headers - t0;
        var respEnd = firstByte;
        if (e && e.responseStart > 0) {
            var dns = e.domainLookupEnd > e.domainLookupStart;
            var connect = e.connectEnd > e.connectStart;
            var setupStart = dns ? e.domainLookupStart : connect ? e.connectStart : e.requestStart;
            if (setupStart - t0 >= 0.5) row('queued', 1, 'browser', 0, setupStart - t0);
            if (dns) row('DNS lookup', 1, 'network', e.domainLookupStart - t0, e.domainLookupEnd - e.domainLookupStart);
            if (connect) {
                var tcpEnd = e.secureConnectionStart || e.connectEnd;
                row('connect', 1, 'network', e.connectStart - t0, tcpEnd - e.connectStart);
                if (e.secureConnectionStart) row('TLS handshake', 1, 'network', e.secureConnectionStart - t0, e.connectEnd - e.secureConnectionStart);
            }
            reqStart = e.requestStart - t0;
            firstByte = e.responseStart - t0;
            respEnd = e.responseEnd - t0;
        }

        var waited = firstByte - reqStart;
        var api = resp.timing.total_ms;
        if (resp.cachedBy) {
            var cache = { browser: 'browser cache', cloudfront: 'CloudFront cache' }[resp.cachedBy] || 'cache';
            row(cache, 1, 'network', reqStart, waited, { note: API_HOST + ' skipped' });
        } else if (!(api <= waited)) {
            row('request', 1, 'network', reqStart, waited);
        } else {
            var leg = (waited - api) / 2;
            row(API_PROD ? 'you → CloudFront → Lambda' : 'you → local server', 1, 'network', reqStart, leg, { est: true });
            var lambda = reqStart + leg;
            var instance = resp.timing.instance_request;
            row(API_HOST, 1, 'code', lambda, api, {
                note: instance === 1 ? 'fresh instance' : instance ? 'warm instance' : null
            });

            timingRequests(resp).forEach(function (r) {
                var start = lambda + (r.start_ms || 0);
                var c = r.client;
                var note = !c ? null : c.conn === 'reused' ? 'reused' : 'new conn';
                var title = !c ? null : c.conn === 'reused'
                    ? 'Over an open connection' + (c.idle_ms ? ', idle for ' + (c.idle_ms >= 1000 ? (c.idle_ms / 1000).toFixed(1) + ' s' : traceMS(c.idle_ms)) : '')
                    : 'Over a new connection, which needed a TCP and TLS handshake first';
                row('Turbopuffer · ' + r.name, 2, 'tpuf', start, r.round_trip_ms || r.server_total_ms, { note: note, title: title });
                if (!c) return;

                var at = start;
                if (c.encode_ms >= 0.1) row('encode JSON', 3, 'code', at, c.encode_ms);
                at += c.encode_ms;
                if (c.conn === 'new') {
                    var parts = [];
                    if (c.dns_ms) parts.push('DNS ' + traceMS(c.dns_ms));
                    if (c.connect_ms) parts.push('TCP ' + traceMS(c.connect_ms));
                    if (c.tls_ms) parts.push('TLS ' + traceMS(c.tls_ms));
                    row('connect', 3, 'network', at, c.conn_ms, { note: parts.join(' · ') || null });
                }
                at += c.conn_ms;

                // Turbopuffer's server time sits between the two network
                // legs. Its embedding, search, and reranking are laid out in
                // that order inside it.
                var server = Math.min(r.server_total_ms || 0, c.send_ms + c.wait_ms);
                var half = (c.send_ms + c.wait_ms - server) / 2;
                row(API_HOST + ' → Turbopuffer', 3, 'network', at, half, { est: true });
                at += half;
                row('Turbopuffer', 3, 'tpuf', at, server, { note: r.cache_temperature ? r.cache_temperature + ' cache' : null });
                var embed = Math.min(r.embedding_ms || 0, server);
                var rerank = Math.min(r.reranking_ms || 0, server - embed);
                if (embed) row('embedding', 4, 'tpuf', at, embed);
                if (embed || rerank) row('query', 4, 'tpuf', at + embed, server - embed - rerank);
                if (rerank) row('reranking', 4, 'tpuf', at + server - rerank, rerank);
                at += server;
                row('Turbopuffer → ' + API_HOST, 3, 'network', at, half, { est: true });
                at += half;
                if (c.read_ms >= 0.1) row('download', 3, 'network', at, c.read_ms);
                at += c.read_ms;
                if (c.decode_ms >= 0.1) row('decode JSON', 3, 'code', at, c.decode_ms);
            });

            if (resp.timing.fusion_ms !== undefined) {
                row(fusionOf(resp) === 'rrf' ? 'RRF fusion' : 'merge results', 2, 'code',
                    lambda + (resp.timing.fusion_start_ms || 0), resp.timing.fusion_ms);
            }
            row(API_PROD ? 'Lambda → CloudFront → you' : 'local server → you', 1, 'network', lambda + api, leg, { est: true });
        }

        if (respEnd > firstByte) row('download', 1, 'network', firstByte, respEnd - firstByte);
        var readStart = Math.max(respEnd, b.headers - t0);
        if (b.read - t0 > readStart) row('read body', 1, 'browser', readStart, b.read - t0 - readStart);
        row('parse JSON', 1, 'browser', b.read - t0, b.parsed - b.read);
        if (b.rendered) row('render', 1, 'browser', b.parsed - t0, b.rendered - b.parsed);
        if (b.painted) row('paint', 1, 'browser', b.rendered - t0, b.painted - b.rendered);

        return { rows: rows, end: end };
    }

    function traceWaterfall(resp) {
        var data = traceRows(resp);
        if (!data) return h('p', { class: 'font-sans text-xs text-slate-500' }, ['No trace for this response.']);
        var scale = data.end > 0 ? 100 / data.end : 0;

        // Identifying details first, as in a tracing tool's header.
        var reqs = timingRequests(resp);
        var meta = [];
        reqs.forEach(function (r) {
            if (r.client && r.client.trace_id) meta.push('trace_id ' + r.client.trace_id + (reqs.length > 1 ? ' (' + r.name + ')' : ''));
        });
        if (reqs[0] && reqs[0].cache_temperature) meta.push(reqs[0].cache_temperature);
        if (reqs[0] && reqs[0].approx_namespace_size) meta.push(reqs[0].approx_namespace_size.toLocaleString() + ' chunks');
        if (resp.prefetched) meta.push('reranked in the background');
        if (resp.cachedBy) meta.push('from ' + ({ browser: 'browser', cloudfront: 'CloudFront' }[resp.cachedBy] || '') + ' cache');

        var legend = h('div', { class: 'flex flex-wrap items-center gap-x-4 gap-y-1 font-sans text-[11px] text-slate-500 dark:text-night-400' },
            TRACE_LEGEND.map(function (item) {
                return h('span', { class: 'inline-flex items-center gap-1.5' }, [
                    h('span', { class: 'inline-block h-2 w-2 rounded-xs ' + TRACE_COLORS[item[0]] }), item[1]
                ]);
            }));

        var rows = data.rows.map(function (r) {
            var left = r.start * scale;
            var width = r.dur * scale;
            return h('div', { class: 'grid grid-cols-[minmax(0,9.5rem)_minmax(0,1fr)_4rem] items-center gap-x-3 py-[3px] sm:grid-cols-[minmax(0,17rem)_minmax(0,1fr)_4.5rem]' }, [
                h('div', {
                    class: 'truncate font-mono text-[11px] ' + (r.depth === 0 ? 'font-semibold text-slate-900 dark:text-night-100' : 'text-slate-600 dark:text-night-300'),
                    style: 'padding-left:' + (r.depth * 0.75) + 'rem',
                    title: r.title || r.label
                }, [r.label, r.note ? h('span', { class: 'hidden text-slate-400 sm:inline dark:text-night-500' }, [' · ' + r.note]) : null]),
                h('div', { class: 'relative h-2.5' }, [
                    h('div', {
                        class: 'absolute top-0 h-full rounded-xs ' + TRACE_COLORS[r.kind],
                        style: 'left:' + Math.min(left, 100) + '%;width:max(2px,' + Math.min(width, 100 - Math.min(left, 100)) + '%)'
                    })
                ]),
                h('div', {
                    class: 'text-right font-mono text-[11px] tabular-nums ' + (r.depth <= 1 ? 'text-slate-900 dark:text-night-100' : 'text-slate-500 dark:text-night-400'),
                    title: r.est ? 'Estimated: half of a round trip, less the time spent at the other end' : null
                }, [(r.est ? '≈' : '') + traceMS(r.dur)])
            ]);
        });

        return h('div', { class: 'mt-3 border-l-2 border-slate-300 py-1 pl-4 dark:border-night-600' }, [
            legend,
            meta.length ? h('div', { class: 'mt-2 font-mono text-[11px] text-slate-500 dark:text-night-400' }, [meta.join(' · ')]) : null,
            h('div', { class: 'mt-2' }, rows),
            h('p', { class: 'mt-2 font-sans text-[11px] text-slate-500 dark:text-night-400' }, [
                '≈ estimated: a network round trip is measured, but not each direction, so each gets half of what’s left after the time spent at the other end.'
            ])
        ]);
    }

    // compactJSON pretty prints JSON, but keeps arrays and objects on one line
    // when they fit. Turbopuffer queries are built from many small
    // expressions like ["body", "BM25", "postgres"], which standard pretty
    // printing spreads over one line per element.
    function compactJSON(value, indent) {
        var MAX_LINE = 96;
        indent = indent || '';

        var inline = inlineJSON(value);
        if (value === null || typeof value !== 'object' || indent.length + inline.length <= MAX_LINE) return inline;

        var inner = indent + '  ';
        if (Array.isArray(value)) {
            return '[\n' + value.map(function (v) { return inner + compactJSON(v, inner); }).join(',\n') + '\n' + indent + ']';
        }
        return '{\n' + Object.keys(value).map(function (k) {
            return inner + JSON.stringify(k) + ': ' + compactJSON(value[k], inner);
        }).join(',\n') + '\n' + indent + '}';
    }

    function inlineJSON(value) {
        if (Array.isArray(value)) return '[' + value.map(inlineJSON).join(', ') + ']';
        if (value !== null && typeof value === 'object') {
            return '{' + Object.keys(value).map(function (k) { return JSON.stringify(k) + ': ' + inlineJSON(value[k]); }).join(', ') + '}';
        }
        return JSON.stringify(value);
    }

    function isTypingTarget(el) {
        if (!el) return false;
        var tag = el.tagName;
        return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
    }

    //////////////////////////////////////////////////////////////////////////
    // API client
    //////////////////////////////////////////////////////////////////////////

    var warmed = false;

    // resourceEntry returns the browser's resource timing entry for a
    // response, or null if there isn't one. Only an entry from this request
    // counts: browsers stop recording entries once their buffer is full.
    function resourceEntry(resp, started) {
        var entries = window.performance && performance.getEntriesByName ? performance.getEntriesByName(resp.url) : [];
        var entry = entries[entries.length - 1];
        return entry && entry.startTime >= started - 1 ? entry : null;
    }

    // cachedBy says which cache served an API response: 'browser' (its HTTP
    // cache, so no network at all), 'cloudfront', or null if it came from the
    // search API. API responses are cacheable for 5 minutes.
    function cachedBy(resp, started) {
        // A response from the browser's cache transfers no bytes. Resource
        // timing only reports sizes for same-origin requests (or ones that
        // allow it with Timing-Allow-Origin), so others never look cached.
        var entry = resourceEntry(resp, started);
        if (entry && entry.transferSize === 0 && entry.decodedBodySize > 0) return 'browser';
        if (/^(Hit|RefreshHit) from cloudfront/i.test(resp.headers.get('x-cache') || '')) return 'cloudfront';
        return null;
    }

    // Asks Turbopuffer to start loading the index into cache as soon as
    // someone shows intent to search, so that their first query is fast.
    function warm() {
        if (warmed) return;
        warmed = true;
        fetch(API_URL + '/warm').catch(function () {});
    }

    // candidatesKey identifies a search for rerank candidates, normalized as
    // the API normalizes it.
    function candidatesKey(q, types) {
        return q.trim().replace(/\s+/g, ' ') + '|' + (types || []).slice().sort().join(',');
    }

    // MAX_CANDIDATES caps how many searches' rerank candidates a searcher
    // remembers, since typing makes a search for every pause.
    var MAX_CANDIDATES = 50;

    // Background reranks. With prefetchRerank on, once typing has paused for
    // PREFETCH_DELAY_MS after a fast search's results came back, the searcher
    // reranks the same search in the background, so that pressing enter can
    // show the reranked results right away. Queries shorter than
    // PREFETCH_MIN_CHARS aren't worth a call to the model. Background results
    // are used for up to PREFETCH_TTL_MS, as long as an API response is
    // cacheable, and at most MAX_PREFETCHES are kept.
    var PREFETCH_DELAY_MS = 500;
    var PREFETCH_MIN_CHARS = 3;
    var PREFETCH_TTL_MS = 5 * 60 * 1000;
    var MAX_PREFETCHES = 20;

    // Searcher runs searches for one UI, debouncing input and making sure
    // that responses arriving out of order never overwrite newer ones.
    //
    // onPainted, if given, is called once results have been rendered and
    // painted, when a response's browser timings (resp.browser) are complete.
    //
    // options.prefetchRerank turns on background reranks (see above).
    function Searcher(onStart, onResult, onError, onPainted, options) {
        // Rerank candidates from fast searches, by candidatesKey.
        this.candidates = {};
        // Background reranks by URL: { promise, at }.
        this.prefetches = {};
        this.prefetchRerank = !!(options && options.prefetchRerank);
        this.prefetchTimer = null;
        this.seq = 0;
        this.inflight = null;
        this.timer = null;
        this.onStart = onStart;
        this.onResult = onResult;
        this.onError = onError;
        this.onPainted = onPainted;
    }

    Searcher.prototype.schedule = function (params) {
        var self = this;
        clearTimeout(this.timer);
        clearTimeout(this.prefetchTimer);
        this.timer = setTimeout(function () { self.run(params); }, DEBOUNCE_MS);
    };

    Searcher.prototype.cancel = function () {
        clearTimeout(this.timer);
        clearTimeout(this.prefetchTimer);
        if (this.inflight) this.inflight.abort();
        this.inflight = null;
        this.seq++;
    };

    // url returns the API URL for a search, or null if there's no query.
    Searcher.prototype.url = function (params) {
        var q = (params.q || '').trim();
        if (!q) return null;

        var query = new URLSearchParams({ q: q });
        if (params.types && params.types.length) query.set('types', params.types.join(','));
        if (params.mode === 'rerank') {
            query.set('mode', 'rerank');
            // The chunks a fast search of the same query found, so that the
            // rerank can score them without retrieving them again. They're
            // signed by the API, and it ignores them if they don't match.
            var candidates = this.candidates[candidatesKey(q, params.types)];
            if (candidates) query.set('candidates', candidates);
        }
        return API_URL + '/search?' + query.toString();
    };

    // request fetches a search, resolving to its response body with the
    // browser's timings for it (body.browser) and its round trip
    // (body.clientMS) attached. Rerank candidates in fast responses are
    // remembered for later reranks.
    Searcher.prototype.request = function (url, params, signal) {
        var self = this;
        var started = performance.now();

        // Moments in the request's life in the browser, for the trace
        // waterfall. All are on the performance.now() clock, as are resource
        // timing entries.
        var browser = { started: started };

        return fetch(url, { signal: signal })
            .then(function (resp) {
                browser.headers = performance.now();
                return resp.text().then(function (text) {
                    browser.read = performance.now();
                    var body;
                    try {
                        body = JSON.parse(text);
                    } catch (e) {
                        body = {};
                    }
                    browser.parsed = performance.now();
                    if (!resp.ok) throw new Error(body.error || ('HTTP ' + resp.status));
                    body.cachedBy = cachedBy(resp, started);
                    browser.entry = resourceEntry(resp, started);
                    body.browser = browser;
                    body.clientMS = browser.parsed - started;
                    // A round trip faster than the search API's own time can
                    // only have come from a cache, even one that couldn't be
                    // identified.
                    if (!body.cachedBy && body.timing && body.clientMS < body.timing.total_ms) body.cachedBy = 'unknown';
                    if (body.rerank_candidates) {
                        if (Object.keys(self.candidates).length >= MAX_CANDIDATES) self.candidates = {};
                        self.candidates[candidatesKey(params.q, params.types)] = body.rerank_candidates;
                    }
                    return body;
                });
            });
    };

    // prefetch starts a background rerank of params's search, unless one
    // has already run.
    Searcher.prototype.prefetch = function (params) {
        var self = this;
        if (document.visibilityState === 'hidden') return;
        var url = this.url({ q: params.q, types: params.types, mode: 'rerank' });
        var existing = this.prefetches[url];
        if (!url || (existing && performance.now() - existing.at < PREFETCH_TTL_MS)) return;

        if (Object.keys(this.prefetches).length >= MAX_PREFETCHES) this.prefetches = {};
        var entry = { at: performance.now() };
        entry.promise = this.request(url, params);
        // A failed background rerank is forgotten, so that pressing enter
        // tries again.
        entry.promise.catch(function () {
            if (self.prefetches[url] === entry) delete self.prefetches[url];
        });
        this.prefetches[url] = entry;
    };

    Searcher.prototype.run = function (params) {
        var self = this;
        this.cancel();

        var url = this.url(params);
        if (!url) {
            this.onResult(null, params);
            return;
        }

        var seq = this.seq;
        var requested = performance.now();
        this.onStart(params);

        // A rerank already running or done in the background is used rather
        // than starting another, falling back to a request of its own if it
        // failed.
        var prefetch = params.mode === 'rerank' && this.prefetches[url];
        if (prefetch && requested - prefetch.at >= PREFETCH_TTL_MS) prefetch = null;
        var promise;
        if (prefetch) {
            promise = prefetch.promise.then(function (body) {
                // When the results were ready to show after enter was
                // pressed: 0 if the background rerank had already finished.
                body.prefetched = { readyMS: Math.max(0, performance.now() - requested) };
                return body;
            }, function () {
                return self.request(url, params);
            });
        } else {
            var controller = new AbortController();
            this.inflight = controller;
            promise = this.request(url, params, controller.signal);
        }

        promise
            .then(function (body) {
                if (seq !== self.seq) return;
                self.inflight = null;
                self.onResult(body, params);

                // Fast results the user then pauses on are likely to be
                // reranked next, so start that in the background.
                if (self.prefetchRerank && params.mode !== 'rerank' && body.rerank_candidates &&
                    params.q.trim().length >= PREFETCH_MIN_CHARS) {
                    self.prefetchTimer = setTimeout(function () { self.prefetch(params); }, PREFETCH_DELAY_MS);
                }

                // A background rerank's browser timings are from when it
                // ran, not from showing it, so rendering it isn't added.
                if (body.prefetched) return;
                var browser = body.browser;
                browser.rendered = performance.now();
                // The browser paints after the next animation frame's
                // callbacks run, so a task queued from one runs just after.
                if (self.onPainted) {
                    requestAnimationFrame(function () {
                        setTimeout(function () {
                            browser.painted = performance.now();
                            if (seq === self.seq) self.onPainted(body);
                        }, 0);
                    });
                }
            })
            .catch(function (err) {
                if (err.name === 'AbortError' || seq !== self.seq) return;
                self.inflight = null;
                self.onError(err, params);
            });
    };

    //////////////////////////////////////////////////////////////////////////
    // Popup (Cmd+K)
    //////////////////////////////////////////////////////////////////////////

    var modal = (function () {
        var input = modalRoot.querySelector('[data-search-input]');
        var form = modalRoot.querySelector('[data-search-form]');
        var resultsEl = modalRoot.querySelector('[data-search-results]');
        var emptyEl = modalRoot.querySelector('[data-search-empty]');
        var bodyEl = modalRoot.querySelector('[data-search-body]');
        var spinner = modalRoot.querySelector('[data-search-spinner]');
        var allLink = modalRoot.querySelector('[data-search-all]');
        var modKey = modalRoot.querySelector('[data-search-mod]');
        var statsEl = modalRoot.querySelector('[data-search-stats]');

        if (!IS_MAC && modKey) modKey.textContent = 'Ctrl';

        var state = { q: '', mode: 'fast', results: [], selected: -1 };
        var lastFocus = null;

        var searcher = new Searcher(
            function () { spinner.classList.remove('hidden'); },
            function (resp, params) {
                spinner.classList.add('hidden');
                state.mode = params.mode;
                state.results = resp ? resp.results : [];
                state.selected = state.results.length ? 0 : -1;
                state.resp = resp;
                render(resp ? null : 'idle');
            },
            function (err) {
                spinner.classList.add('hidden');
                state.results = [];
                render('error', err.message);
            }
        );

        function isOpen() {
            return !modalRoot.classList.contains('hidden');
        }

        function open(initialQuery) {
            if (isOpen()) {
                input.select();
                return;
            }
            lastFocus = document.activeElement;
            modalRoot.classList.remove('hidden');
            document.documentElement.classList.add('overflow-hidden');
            if (typeof initialQuery === 'string') input.value = initialQuery;
            input.focus();
            input.select();
            start();
        }

        // Fills in a popup that's just been opened.
        function start() {
            warm();
            if (input.value.trim()) search('fast');
            else render('idle');
        }

        function close() {
            if (!isOpen()) return;
            searcher.cancel();
            spinner.classList.add('hidden');
            modalRoot.classList.add('hidden');
            document.documentElement.classList.remove('overflow-hidden');
            if (lastFocus && lastFocus.focus) lastFocus.focus();
        }

        function search(mode) {
            state.q = input.value;
            allLink.href = '/search' + (state.q.trim() ? '?q=' + encodeURIComponent(state.q.trim()) + (mode === 'rerank' ? '&mode=rerank' : '') : '');
            if (mode === 'rerank') searcher.run({ q: state.q, mode: mode });
            else searcher.schedule({ q: state.q, mode: mode });
        }

        function select(index) {
            if (!state.results.length) return;
            state.selected = (index + state.results.length) % state.results.length;
            var items = resultsEl.children;
            for (var i = 0; i < items.length; i++) {
                items[i].setAttribute('aria-selected', i === state.selected ? 'true' : 'false');
            }
            var el = items[state.selected];
            if (el && el.scrollIntoView) el.scrollIntoView({ block: 'nearest' });
        }

        function renderStats(resp) {
            clear(statsEl);
            if (!resp) {
                statsEl.classList.add('hidden');
                return;
            }
            statsEl.classList.remove('hidden');
            statsEl.appendChild(statsGrid(resp, true));
        }

        function render(status, message) {
            clear(resultsEl);
            clear(emptyEl);
            emptyEl.classList.add('hidden');
            renderStats(status ? null : state.resp);

            if (status === 'idle') {
                emptyEl.classList.remove('hidden');
                emptyEl.appendChild(h('p', { class: 'mb-3' }, ['Hybrid search over everything on this site, running on ', h('a', { href: 'https://turbopuffer.com', class: 'border-b border-slate-300 hover:border-slate-600 dark:border-night-600 dark:hover:border-night-300' }, ['Turbopuffer']), ': BM25 and vector results fused as you type, or ', h('kbd', { class: 'search_kbd' }, [IS_MAC ? '⌘' : 'Ctrl']), ' ', h('kbd', { class: 'search_kbd' }, ['↵']), ' to rerank with a model. Try:']));
                emptyEl.appendChild(h('div', { class: 'flex flex-wrap gap-2' }, EXAMPLES.map(function (ex) {
                    return h('button', {
                        type: 'button',
                        class: 'rounded-full border border-slate-300 px-3 py-1 text-slate-600 transition-colors hover:border-slate-500 hover:text-slate-900 dark:border-night-600 dark:text-night-300 dark:hover:border-night-400 dark:hover:text-white',
                        onclick: function () { input.value = ex; input.focus(); search('fast'); }
                    }, [ex]);
                })));
                return;
            }

            if (status === 'error') {
                emptyEl.classList.remove('hidden');
                emptyEl.appendChild(h('p', {}, ['Search failed: ' + message]));
                return;
            }

            if (!state.results.length) {
                emptyEl.classList.remove('hidden');
                emptyEl.appendChild(h('p', {}, ['No results for “' + state.q.trim() + '”.']));
                return;
            }

            state.results.forEach(function (result, i) {
                resultsEl.appendChild(renderItem(result, i));
            });
            bodyEl.scrollTop = 0;
        }

        function renderItem(result, i) {
            var info = typeInfo(result.type);
            var hasTitle = !!result.title;

            var main = h('div', { class: 'min-w-0 flex-1' }, [
                hasTitle ? h('div', { class: 'flex items-baseline gap-2' }, [
                    h('span', { class: 'truncate font-sans text-[15px] font-medium text-slate-900 dark:text-night-100' }, [result.title]),
                    result.heading ? h('span', { class: 'hidden truncate font-sans text-xs text-slate-500 dark:text-night-400 sm:inline' }, ['§ ' + result.heading]) : null
                ]) : null,
                result.snippet ? h('p', {
                    class: 'mt-0.5 font-serif text-sm leading-snug text-slate-600 dark:text-night-400 ' + (hasTitle ? 'line-clamp-1' : 'line-clamp-2 text-[15px] text-slate-800 dark:text-night-200')
                }, snippetNodes(result.snippet)) : null
            ]);

            var signals = signalParts(result);
            var meta = h('div', { class: 'hidden shrink-0 flex-col items-end gap-1 pt-0.5 font-sans text-[11px] text-slate-500 dark:text-night-400 sm:flex' }, [
                h('span', { class: 'flex items-center gap-1.5' }, [typeDot(result.type), info.label].concat(result.published_at ? [h('span', { class: 'text-slate-300 dark:text-night-600', 'aria-hidden': 'true' }, ['·']), formatDate(result.published_at, true)] : [])),
                signals.length ? h('span', { class: 'flex gap-1' }, signals.map(function (sig) {
                    var label = ({ keyword: 'bm25', semantic: 'vec', fuzzy: 'fuzzy' })[sig[0]];
                    return term(label, label + ' ' + sig[1], 'cursor-help rounded-sm bg-slate-200/70 px-1 font-mono text-[10px] text-slate-600 group-aria-selected:bg-white/70 dark:bg-night-700 dark:text-night-300 dark:group-aria-selected:bg-night-600');
                })) : null
            ]);

            return h('li', { role: 'option', 'aria-selected': i === state.selected ? 'true' : 'false', class: 'group' }, [
                h('a', {
                    href: result.url,
                    class: 'flex items-start gap-3 rounded-lg px-3 py-2.5 transition-colors group-aria-selected:bg-slate-200/60 dark:group-aria-selected:bg-night-700',
                    onmousemove: function () { if (state.selected !== i) select(i); }
                }, [
                    h('span', { class: 'pt-[7px] sm:hidden' }, [typeDot(result.type)]),
                    main,
                    meta
                ])
            ]);
        }

        input.addEventListener('input', function () {
            search('fast');
        });

        form.addEventListener('submit', function (e) {
            e.preventDefault();
        });

        input.addEventListener('keydown', function (e) {
            if (e.key === 'ArrowDown' || (e.key === 'n' && e.ctrlKey)) {
                e.preventDefault();
                select(state.selected + 1);
            } else if (e.key === 'ArrowUp' || (e.key === 'p' && e.ctrlKey)) {
                e.preventDefault();
                select(state.selected - 1);
            } else if (e.key === 'Enter') {
                e.preventDefault();
                if (e.metaKey || e.ctrlKey) {
                    search('rerank');
                } else if (state.selected >= 0 && state.results[state.selected]) {
                    window.location.href = state.results[state.selected].url;
                } else if (input.value.trim()) {
                    window.location.href = allLink.href;
                }
            }
        });

        modalRoot.addEventListener('click', function (e) {
            if (e.target.closest('[data-search-close]')) close();
        });

        // This file is only loaded the first time search is wanted, and the
        // script that loads it (in views/_search.tmpl.html) opens the popup
        // without waiting for it. Pick up from there, including a query typed
        // in the meantime.
        if (isOpen()) {
            lastFocus = modalRoot.returnFocus;
            start();
        }

        return { open: open, close: close, isOpen: isOpen };
    })();

    //////////////////////////////////////////////////////////////////////////
    // Full search page (/search)
    //////////////////////////////////////////////////////////////////////////

    var page = (function () {
        var root = document.getElementById('search_page');
        if (!root) return null;

        var input = root.querySelector('[data-search-input]');
        var form = root.querySelector('[data-search-form]');
        var spinner = root.querySelector('[data-search-spinner]');
        var facetsEl = root.querySelector('[data-search-facets]');
        var statsPanel = root.querySelector('[data-search-stats-panel]');
        var summaryEl = root.querySelector('[data-search-summary]');
        var modeEl = root.querySelector('[data-search-mode]');
        var resultsEl = root.querySelector('[data-search-results]');
        var emptyEl = root.querySelector('[data-search-empty]');

        var state = { q: '', types: [], mode: 'fast' };
        var lastResponse = null;

        var searcher = new Searcher(
            function () { spinner.classList.remove('hidden'); },
            function (resp) {
                spinner.classList.add('hidden');
                lastResponse = resp;
                render();
            },
            function (err) {
                spinner.classList.add('hidden');
                lastResponse = null;
                render('Search failed: ' + err.message);
            },
            function (resp) { renderTrace(resp); },
            // Pressing enter on this page reranks, so pausing while typing
            // starts the rerank in the background. Not in the popup, where
            // enter opens a result instead.
            { prefetchRerank: true }
        );

        function readURL() {
            var params = new URLSearchParams(window.location.search);
            state.q = params.get('q') || '';
            state.types = (params.get('types') || '').split(',').filter(function (t) { return TYPES[t]; });
            state.mode = params.get('mode') === 'rerank' ? 'rerank' : 'fast';
        }

        function writeURL() {
            var params = new URLSearchParams();
            if (state.q.trim()) params.set('q', state.q.trim());
            if (state.types.length) params.set('types', state.types.join(','));
            if (state.mode === 'rerank') params.set('mode', 'rerank');
            var qs = params.toString();
            window.history.replaceState(null, '', window.location.pathname + (qs ? '?' + qs : ''));
        }

        function search(immediate) {
            writeURL();
            // In the Dead Letters theme, a few searches are for someone, and not for
            // pages (views/_dead_light_js.tmpl.html).
            if (window.deadSearch && window.deadSearch(state.q)) {
                searcher.cancel();
                spinner.classList.add('hidden');
                lastResponse = null;
                render('She isn’t in the index.');
                return;
            }
            var params = { q: state.q, types: state.types, mode: state.mode };
            if (immediate) searcher.run(params);
            else searcher.schedule(params);
        }

        //
        // Rendering
        //

        function render(errorMessage) {
            var resp = lastResponse;

            clear(resultsEl);
            clear(emptyEl);
            clear(summaryEl);
            clear(modeEl);

            renderFacets(resp ? resp.facets : null);
            renderStatsPanel(resp);

            if (errorMessage) {
                emptyEl.textContent = errorMessage;
                return;
            }

            if (!resp) {
                renderIntro();
                return;
            }

            summaryEl.textContent = resp.results.length
                ? 'Top ' + resp.results.length + ' results for “' + resp.query + '”'
                : '';
            modeEl.appendChild(resp.mode === 'rerank'
                ? h('span', {}, ['Reranked by ', term('zerank', 'zerank-2', TERM_CLASS + ' font-medium text-slate-700 dark:text-night-200')])
                : h('span', {}, [term('hybrid', 'Hybrid'), ', fused by ', term('rrf', 'RRF'), h('span', { class: 'hidden sm:inline' }, [' · press ', h('kbd', { class: 'search_kbd' }, ['↵']), ' to rerank'])]));

            if (!resp.results.length) {
                emptyEl.textContent = 'No results for “' + resp.query + '”.';
                return;
            }

            resp.results.forEach(function (result) {
                resultsEl.appendChild(renderResult(result, resp));
            });
        }

        function renderIntro() {
            emptyEl.appendChild(h('p', { class: 'mb-4 text-sm' }, ['Try one of these, or press ', h('kbd', { class: 'search_kbd' }, [IS_MAC ? '⌘' : 'Ctrl']), ' ', h('kbd', { class: 'search_kbd' }, ['K']), ' on any page to search from there.']));
            emptyEl.appendChild(h('div', { class: 'flex flex-wrap justify-center gap-2' }, EXAMPLES.map(function (ex) {
                return h('button', {
                    type: 'button',
                    class: 'rounded-full border border-slate-300 px-4 py-1.5 text-sm text-slate-600 transition-colors hover:border-slate-500 hover:text-slate-900 dark:border-night-600 dark:text-night-300 dark:hover:border-night-400 dark:hover:text-white',
                    onclick: function () { input.value = ex; state.q = ex; state.mode = 'fast'; search(true); }
                }, [ex]);
            })));
        }

        function renderFacets(facets) {
            clear(facetsEl);
            if (!facets) return;

            var counts = {};
            (facets.types || []).forEach(function (f) { counts[f.value] = f.count; });

            TYPE_ORDER.forEach(function (type) {
                var active = state.types.indexOf(type) !== -1;
                var count = counts[type];
                if (!active && !count) return;

                facetsEl.appendChild(h('button', {
                    type: 'button',
                    'aria-pressed': active ? 'true' : 'false',
                    class: 'flex items-center gap-2 rounded-md border px-3 py-1 font-sans text-[13px] transition-colors ' + (active
                        ? 'border-slate-800 bg-slate-800 text-white dark:border-night-200 dark:bg-night-200 dark:text-night-900'
                        : 'border-slate-300 bg-white/50 text-slate-700 hover:border-slate-500 dark:border-night-700 dark:bg-transparent dark:text-night-300 dark:hover:border-night-500'),
                    onclick: function () {
                        state.types = active
                            ? state.types.filter(function (t) { return t !== type; })
                            : state.types.concat([type]);
                        search(true);
                    }
                }, [
                    typeDot(type),
                    typeInfo(type).plural,
                    count ? h('span', { class: active ? 'text-slate-300 dark:text-night-600' : 'text-slate-400 dark:text-night-500' }, [String(count)]) : null
                ]));
            });
        }

        // Atoms are short posts that mostly don't have titles, so rather than
        // promoting their text to a headline, they're rendered the way they
        // are on /atoms: a compact date, an optional bold title, and serif
        // body copy.
        // snippetBlock wraps a result's snippet. On small screens, the result's
        // image floats to the right of the snippet, so the title above keeps
        // the full width. On larger screens, the image is shown beside the
        // whole result instead (see renderResult). The margin goes on the
        // wrapper so that the image lines up with the snippet's first line.
        function snippetBlock(result, marginClass, pClass) {
            if (!result.snippet) return null;
            var p = h('p', { class: pClass }, snippetNodes(result.snippet));
            if (!result.image_url) {
                p.className = marginClass + ' ' + pClass;
                return p;
            }
            return h('div', { class: marginClass + ' flow-root' }, [
                h('div', { class: 'float-right ml-4 mt-1 sm:hidden' }, [image(result.image_url, 'aspect-square w-20 rounded-md object-cover shadow-xs ring-1 ring-black/5')]),
                p
            ]);
        }

        function renderAtomText(result, resp) {
            var d = new Date(result.published_at);
            var date = isNaN(d) ? '' : d.getUTCFullYear() + ' / ' + d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });

            return h('div', { class: 'min-w-0 flex-1' }, [
                h('div', { class: 'flex items-center gap-2 font-sans text-[11px]' }, [
                    typeDot(result.type),
                    h('span', { class: 'font-medium uppercase tracking-wider text-slate-500 dark:text-night-400' }, [typeInfo(result.type).label]),
                    h('span', { class: 'text-slate-300 dark:text-night-600', 'aria-hidden': 'true' }, ['/']),
                    h('span', { class: 'font-bold tracking-tighter text-proseLinks dark:text-proseInvertLinks' }, [date])
                ]),
                result.title ? h('h2', { class: 'mt-3 font-sans text-base font-bold leading-snug text-proseLinks decoration-slate-400 decoration-1 underline-offset-4 group-hover:underline dark:text-proseInvertLinks' }, [result.title]) : null,
                snippetBlock(result, result.title ? 'mt-2' : 'mt-3',
                    'line-clamp-5 hyphens-auto font-serif text-base leading-[1.75] text-proseBody dark:text-proseInvertBody'),
                renderResultSignals(result, resp)
            ]);
        }

        // resultCard makes a clickable card for a result. It's deliberately
        // not an <a>: browsers won't select text inside links (dragging drags
        // the link instead), and results should be copyable. So the card
        // navigates itself, except when a click ends a text selection, and
        // mimics a link otherwise: middle or modified clicks open a new tab,
        // and it's focusable and opens on enter.
        function resultCard(url, cls, children) {
            function open(newTab) {
                if (newTab) window.open(url, '_blank', 'noopener');
                else window.location.href = url;
            }

            return h('div', {
                role: 'link',
                tabindex: '0',
                'data-href': url,
                class: cls,
                onclick: function (e) {
                    var selection = window.getSelection();
                    if (selection && !selection.isCollapsed && this.contains(selection.anchorNode)) return;
                    open(e.metaKey || e.ctrlKey || e.shiftKey);
                },
                onauxclick: function (e) {
                    if (e.button === 1) open(true);
                },
                onkeydown: function (e) {
                    if (e.key === 'Enter') open(e.metaKey || e.ctrlKey);
                }
            }, children);
        }

        function renderResult(result, resp) {
            var info = typeInfo(result.type);
            var hasTitle = !!result.title;

            var meta = h('div', { class: 'flex items-center gap-2 font-sans text-[11px] font-medium uppercase tracking-wider text-slate-500 dark:text-night-400' }, [
                typeDot(result.type),
                info.label,
                result.published_at ? h('span', { class: 'text-slate-300 dark:text-night-600', 'aria-hidden': 'true' }, ['/']) : null,
                result.published_at ? h('span', { class: 'font-normal' }, [formatDate(result.published_at)]) : null
            ]);

            var text = result.type === 'atom' ? renderAtomText(result, resp) : h('div', { class: 'min-w-0 flex-1' }, [
                meta,
                hasTitle ? h('h2', { class: 'mt-2 font-serif text-[1.4rem] leading-tight text-proseLinks decoration-slate-300 decoration-1 underline-offset-4 group-hover:underline dark:text-proseInvertLinks dark:decoration-night-600' }, [result.title]) : null,
                result.heading ? h('div', { class: 'mt-1.5 font-sans text-sm text-slate-500 dark:text-night-400' }, ['§ ' + result.heading]) : null,
                snippetBlock(result, 'mt-2.5', hasTitle
                    ? 'font-serif text-[1.05rem] leading-relaxed text-proseBody dark:text-proseInvertBody ' + (result.type === 'sequence' ? 'line-clamp-6' : 'line-clamp-3')
                    : 'line-clamp-4 font-serif text-[1.15rem] leading-relaxed text-proseLinks decoration-slate-300 decoration-1 underline-offset-4 group-hover:underline dark:text-proseInvertLinks dark:decoration-night-600'),
                renderResultSignals(result, resp)
            ]);

            // Larger screens show the image beside the whole result. Small
            // screens float it into the snippet instead (see snippetBlock).
            var thumb = result.image_url
                ? h('div', { class: 'hidden shrink-0 self-center sm:block' }, [image(result.image_url, 'aspect-square w-36 rounded-lg object-cover shadow-xs ring-1 ring-black/5 md:w-40')])
                : null;

            return h('li', {}, [
                resultCard(result.url,
                    'group -mx-4 flex cursor-pointer gap-6 rounded-xl px-4 py-6 transition-colors hover:bg-white/70 focus-visible:bg-white/70 focus-visible:outline-hidden dark:hover:bg-night-900/50 dark:focus-visible:bg-night-900/50 md:-mx-6 md:px-6',
                    [text, thumb])
            ]);
        }

        // renderResultSignals shows how a result was found and scored: its
        // rank in each signal, recency boost, and final fused or reranked
        // score.
        function renderResultSignals(result, resp) {
            var x = result.xray;
            var items = signalParts(result).map(function (sig) {
                // The fuzzy subquery is ordered by recency, so its score is just
                // the recency boost (shown separately) and is left out.
                var score = sig[0] === 'fuzzy' ? null : x.scores[sig[0]];
                return [sig[0], sig[1] + (typeof score === 'number' ? ' (' + (sig[0] === 'semantic' ? score.toFixed(3) : score.toFixed(1)) + ')' : '')];
            });
            if (typeof x.recency === 'number') items.push(['recency', x.recency.toFixed(2)]);
            if (x.fused_chunks > 1) items.push(['sections', String(x.fused_chunks)]);
            // A search with a single subquery isn't fused (see fuseRRF), and
            // its score is a cosine similarity.
            var unfused = fusionOf(resp) === 'none';
            items.push(resp.mode === 'rerank'
                ? ['rerank', result.score.toPrecision(4)]
                : unfused ? ['similarity', result.score.toFixed(3)] : ['rrf', result.score.toFixed(4)]);

            return h('div', { class: 'mt-3 flex flex-wrap gap-x-4 gap-y-1 font-sans text-[11px] text-slate-400 dark:text-night-500' }, items.map(function (item) {
                return h('span', {}, [term(item[0], item[0]), ' ', h('span', { class: 'font-mono text-slate-600 dark:text-night-400' }, [item[1]])]);
            }));
        }

        // The panel is rebuilt for every search, so remember which sections
        // are open to keep them that way while typing.
        var openSections = {};
        var traceBox = null;

        function section(key, title, content) {
            return h('details', {
                class: 'group/section mt-3 px-2',
                open: !!openSections[key],
                ontoggle: function (e) { openSections[key] = e.target.open; }
            }, [
                // A custom marker, since the native one's spacing can't be styled
                // consistently across browsers.
                h('summary', { class: 'flex cursor-pointer select-none list-none items-center gap-[7px] font-sans text-[11px] font-semibold uppercase tracking-[0.12em] text-slate-500 hover:text-slate-900 dark:text-night-400 dark:hover:text-night-200 [&::-webkit-details-marker]:hidden' }, [
                    h('span', { class: 'text-[9px] transition-transform group-open/section:rotate-90', 'aria-hidden': 'true' }, ['▶']),
                    title
                ]),
                content
            ]);
        }

        function renderStatsPanel(resp) {
            clear(statsPanel);
            traceBox = null;
            if (!resp) {
                statsPanel.classList.add('hidden');
                return;
            }
            statsPanel.classList.remove('hidden');

            traceBox = h('div', {}, [traceWaterfall(resp)]);
            statsPanel.appendChild(h('div', {}, [
                h('div', { class: 'border-y border-slate-300 dark:border-night-700' }, [statsGrid(resp, false)]),
                section('trace', 'Trace', traceBox),
                section('query', 'Turbopuffer query', h('pre', { class: 'mt-3 max-h-[32rem] overflow-auto border-l-2 border-slate-300 py-1 pl-4 font-mono text-[11px] leading-[1.45] text-slate-700 dark:border-night-600 dark:text-night-300' }, [
                    compactJSON(resp.request)
                ]))
            ]));
        }

        // Once results have been painted, the trace can include rendering
        // and painting them.
        function renderTrace(resp) {
            if (!traceBox || resp !== lastResponse) return;
            clear(traceBox);
            traceBox.appendChild(traceWaterfall(resp));
        }

        //
        // Events
        //

        input.addEventListener('input', function () {
            warm();
            state.q = input.value;
            state.mode = 'fast';
            search(false);
        });
        input.addEventListener('focus', warm);

        form.addEventListener('submit', function (e) {
            e.preventDefault();
            state.q = input.value;
            state.mode = 'rerank';
            search(true);
        });

        readURL();
        input.value = state.q;
        if (state.q.trim()) {
            warm();
            search(true);
        } else {
            render();
            input.focus();
        }

        return {
            focus: function () { input.focus(); input.select(); }
        };
    })();

    //////////////////////////////////////////////////////////////////////////
    // Global shortcuts and triggers
    //////////////////////////////////////////////////////////////////////////

    document.addEventListener('keydown', function (e) {
        if (e.key === 'k' && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey) {
            e.preventDefault();
            if (page) {
                page.focus();
            } else if (modal.isOpen()) {
                modal.close();
            } else {
                modal.open();
            }
        } else if (e.key === '/' && !e.metaKey && !e.ctrlKey && !isTypingTarget(document.activeElement)) {
            e.preventDefault();
            if (page) page.focus();
            else modal.open();
        } else if (e.key === 'Escape' && modal.isOpen()) {
            e.preventDefault();
            modal.close();
        }
    });

    // Elements like the magnifying glass in the nav link to /search, which
    // still works without JavaScript, but open the popup instead when it's
    // available.
    document.addEventListener('click', function (e) {
        var trigger = e.target.closest && e.target.closest('[data-search-open]');
        if (!trigger || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        if (page) page.focus();
        else modal.open();
    });
})();
