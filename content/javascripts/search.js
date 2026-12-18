/**
 * Search for brandur.org, backed by the search API in modules/ssearch (a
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

    var EXAMPLES = ['postgres job queues', 'why do microservices hurt', 'idempotency', 'travels in iceland'];

    var IS_MAC = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

    var modalRoot = document.getElementById('search_modal');
    if (!modalRoot) return;
    var API_URL = (modalRoot.getAttribute('data-api-url') || '/api').replace(/\/$/, '');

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
    // stats, shown in a tooltip when a term is hovered. They're condensed from
    // the glossary on /search (pages/search.tmpl.html), which isn't available
    // in the popup on other pages. Keep the two in sync.
    var TERMS = {
        hybrid: ['Hybrid search', 'Several searches run at once, each finding results a different way, and their rankings are combined into one.'],
        keyword: ['Keyword', 'Matches the words you typed. “#1” is this result’s rank in keyword search, and the number in parentheses is its BM25 score (higher is better).'],
        bm25: ['bm25 · keyword rank', 'This result’s rank in keyword search, which matches the words you typed and scores them with BM25, the standard full-text ranking function.'],
        semantic: ['Semantic', 'Matches by meaning, comparing embedding vectors. “#1” is this result’s rank in semantic search, and the number is cosine distance (lower is closer; under ~0.65 is a strong match, over ~0.8 weak).'],
        vec: ['vec · semantic rank', 'This result’s rank in semantic (vector) search, which matches by meaning using embeddings.'],
        fuzzy: ['Fuzzy', 'Typo-tolerant title matching, for short queries. “#1” is this result’s rank in it.'],
        recency: ['Recency', 'A boost for newer content: 1.0 today, 0.5 at three years old, toward 0 after. Added to the keyword score.'],
        sections: ['Sections', 'How many of this result’s chunks matched. Content is indexed in sections of up to ~2,000 characters, merged back into one result.'],
        rrf: ['RRF', 'Reciprocal rank fusion: each signal gives a result weight ÷ (k + rank), and the score is the sum. Computed in the search API from the signals’ ranks.'],
        similarity: ['Similarity', 'Only semantic search ran (the query was all common words), so the score is 1 − cosine distance instead of RRF.'],
        rerank: ['Rerank', 'This result’s relevance score from zerank-2, a model that reads the query and each result together. Higher is better.'],
        zerank: ['zerank-2', 'ZeroEntropy’s reranking model. It reads the query and each result together, catching nuance embeddings miss, but is too slow to run over the whole index, so it only reranks the top candidates.'],
        search: ['Search', 'Turbopuffer’s time for the request that produced the results, including embedding the query. While typing, it’s the only request; after ↵, it includes running the reranking model.'],
        signals: ['Signals', 'The keyword, semantic, and fuzzy searches, run unfused so each result’s rank in each is known. While typing, they’re fused in the search API; after ↵, they run alongside the reranked search.'],
        facets: ['Facets', 'Counts of keyword matches by type and year, which power the filter pills. They come back in the same Turbopuffer request as the signals.'],
        fusion: ['Fusion', 'Combining the signals’ rankings into one with RRF. It runs in the search API after Turbopuffer returns, which lets one Turbopuffer request return the signals and facets together.'],
        cache: ['Hot / warm / cold', 'How much data came from Turbopuffer’s SSD and memory cache versus object storage (slower). Warm is a mix.'],
        roundtrip: ['Round trip', 'Time measured by your browser, including the hop to the search API on Lambda, and the search API’s own round trip to Turbopuffer. Repeat searches within 5 minutes are cached by your browser or CloudFront, and skip the search API entirely.'],
        index: ['Index', 'Chunks in the Turbopuffer namespace: content split into sections of up to ~2,000 characters, each with a 1,024-dimension Nemotron embedding.']
    };

    var TERM_CLASS = 'cursor-help underline decoration-slate-400/60 decoration-dotted underline-offset-[3px] dark:decoration-slate-500/70';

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
                class: 'pointer-events-none fixed z-[60] max-w-[17rem] rounded-md bg-slate-900 px-3 py-2 font-sans text-xs normal-case leading-snug tracking-normal text-slate-200 shadow-lg dark:bg-slate-100 dark:text-slate-700'
            });
            document.body.appendChild(tooltipEl);
        }
        clear(tooltipEl);
        tooltipEl.appendChild(h('div', { class: 'mb-0.5 font-semibold text-white dark:text-slate-900' }, [def[0]]));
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
            nodes.push(h('code', { class: 'font-mono text-[0.85em]' }, marked(r[0], r[1])));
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

    function statsGrid(resp, compact) {
        var reqs = timingRequests(resp);
        var s = reqs[0];
        var others = reqs.slice(1);

        function stat(label, value, detail) {
            return h('div', { class: 'flex flex-col justify-center text-center ' + (compact ? 'px-3 py-2.5 sm:px-5 sm:py-4' : 'px-4 py-3.5 md:px-9 md:py-9') }, [
                h('div', { class: (compact ? 'text-[9px]' : 'text-[10px]') + ' font-sans font-semibold uppercase tracking-[0.12em] text-slate-500 dark:text-slate-400' }, [label]),
                h('div', { class: (compact ? 'mt-0.5 text-lg' : 'mt-1 text-[1.7rem]') + ' font-serif leading-tight tabular-nums text-proseLinks dark:text-proseInvertLinks' }, [value]),
                detail ? h('div', { class: (compact ? 'text-xs leading-snug' : 'mt-0.5 text-sm') + ' font-serif italic text-slate-500 dark:text-slate-400' }, [detail]) : null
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
                    ? h('span', {}, [value.replace(' ms', ''), h('span', { class: 'px-1 text-slate-300 dark:text-slate-600' }, ['/'])])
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
                h('span', { class: 'block' }, [compact ? 'in same request' : 'in the same request']),
                h('span', { class: 'block' }, fusionOf(resp) === 'none'
                    ? ['one signal, unfused']
                    : ['+ ', msFine(resp.timing.fusion_ms), ' ', term('fusion', compact ? 'RRF' : 'RRF fusion')])
            ]);
        }

        // The search API's longest round trip to Turbopuffer, network
        // included, when it reports one.
        var roundTrips = reqs.map(function (r) { return r.round_trip_ms; }).filter(function (n) { return typeof n === 'number'; });
        var roundTripDetail;
        if (resp.cachedBy) {
            // Served from a cache, so the search API wasn't involved, and all
            // its timings are from when the search first ran.
            var cacheName = resp.cachedBy === 'browser' ? 'browser' : resp.cachedBy === 'cloudfront' ? 'CloudFront' : null;
            roundTripDetail = h('span', {}, [
                h('span', { class: 'block' }, [cacheName ? 'from ' + cacheName + ' cache' : 'from cache']),
                h('span', { class: 'block' }, [(compact ? 'initially took ' : 'search initially took ') + ms(resp.timing.total_ms)])
            ]);
        } else {
            roundTripDetail = h('span', {}, [
                h('span', { class: 'block' }, [ms(resp.timing.total_ms) + ' in search API']),
                roundTrips.length ? h('span', { class: 'block' }, [ms(Math.max.apply(null, roundTrips)) + (compact ? ' Turbopuffer' : ' to Turbopuffer')]) : null
            ]);
        }

        return h('div', {
            class: compact
                // Cells carry the vertical padding so dividers run the full
                // height, meeting the rules above and below the grid.
                ? 'grid grid-cols-2 py-1.5 sm:grid-cols-4 sm:divide-x sm:divide-slate-200 sm:py-0 dark:sm:divide-slate-700/80'
                : 'grid grid-cols-2 py-2.5 md:grid-cols-4 md:divide-x md:divide-slate-300 md:py-0 dark:md:divide-slate-700'
        }, [
            stat(term('search', 'Search'), ms(s.server_total_ms), searchDetail),
            stat(secondLabel, secondValue, secondDetail),
            stat(term('roundtrip', 'Round trip'), ms(resp.clientMS), roundTripDetail),
            stat(term('index', 'Index'), (s.approx_namespace_size || 0).toLocaleString(), compact ? 'chunks' : 'chunks, 1,024-dim Nemotron vectors')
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

    // cachedBy says which cache served an API response: 'browser' (its HTTP
    // cache, so no network at all), 'cloudfront', or null if it came from the
    // search API. API responses are cacheable for 5 minutes.
    function cachedBy(resp, started) {
        // A response from the browser's cache transfers no bytes. Resource
        // timing only reports sizes for same-origin requests (or ones that
        // allow it with Timing-Allow-Origin), so others never look cached.
        // Only an entry from this request counts: browsers stop recording
        // entries once their buffer is full.
        var entries = window.performance && performance.getEntriesByName ? performance.getEntriesByName(resp.url) : [];
        var entry = entries[entries.length - 1];
        if (entry && entry.startTime >= started - 1 && entry.transferSize === 0 && entry.decodedBodySize > 0) return 'browser';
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

    // Searcher runs searches for one UI, debouncing input and making sure
    // that responses arriving out of order never overwrite newer ones.
    function Searcher(onStart, onResult, onError) {
        this.seq = 0;
        this.inflight = null;
        this.timer = null;
        this.onStart = onStart;
        this.onResult = onResult;
        this.onError = onError;
    }

    Searcher.prototype.schedule = function (params) {
        var self = this;
        clearTimeout(this.timer);
        this.timer = setTimeout(function () { self.run(params); }, DEBOUNCE_MS);
    };

    Searcher.prototype.cancel = function () {
        clearTimeout(this.timer);
        if (this.inflight) this.inflight.abort();
        this.inflight = null;
        this.seq++;
    };

    Searcher.prototype.run = function (params) {
        var self = this;
        this.cancel();

        var q = (params.q || '').trim();
        if (!q) {
            this.onResult(null, params);
            return;
        }

        var query = new URLSearchParams({ q: q });
        if (params.types && params.types.length) query.set('types', params.types.join(','));
        if (params.mode === 'rerank') query.set('mode', 'rerank');

        var seq = this.seq;
        var controller = new AbortController();
        this.inflight = controller;
        var started = performance.now();
        this.onStart(params);

        fetch(API_URL + '/search?' + query.toString(), { signal: controller.signal })
            .then(function (resp) {
                return resp.json().catch(function () { return {}; }).then(function (body) {
                    if (!resp.ok) throw new Error(body.error || ('HTTP ' + resp.status));
                    body.cachedBy = cachedBy(resp, started);
                    return body;
                });
            })
            .then(function (body) {
                if (seq !== self.seq) return;
                self.inflight = null;
                body.clientMS = performance.now() - started;
                // A round trip faster than the search API's own time can only
                // have come from a cache, even one that couldn't be identified.
                if (!body.cachedBy && body.timing && body.clientMS < body.timing.total_ms) body.cachedBy = 'unknown';
                self.onResult(body, params);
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
            warm();
            if (typeof initialQuery === 'string') input.value = initialQuery;
            input.focus();
            input.select();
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
                emptyEl.appendChild(h('p', { class: 'mb-3' }, ['Hybrid search over everything on this site, running on ', h('a', { href: 'https://turbopuffer.com', class: 'border-b border-slate-300 hover:border-slate-600 dark:border-slate-600 dark:hover:border-slate-300' }, ['Turbopuffer']), ': BM25 and vector results fused as you type, or ', h('kbd', { class: 'search_kbd' }, [IS_MAC ? '⌘' : 'Ctrl']), ' ', h('kbd', { class: 'search_kbd' }, ['↵']), ' to rerank with a model. Try:']));
                emptyEl.appendChild(h('div', { class: 'flex flex-wrap gap-2' }, EXAMPLES.map(function (ex) {
                    return h('button', {
                        type: 'button',
                        class: 'rounded-full border border-slate-300 px-3 py-1 text-slate-600 transition-colors hover:border-slate-500 hover:text-slate-900 dark:border-slate-600 dark:text-slate-300 dark:hover:border-slate-400 dark:hover:text-white',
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
                    h('span', { class: 'truncate font-sans text-[15px] font-medium text-slate-900 dark:text-slate-100' }, [result.title]),
                    result.heading ? h('span', { class: 'hidden truncate font-sans text-xs text-slate-500 dark:text-slate-400 sm:inline' }, ['§ ' + result.heading]) : null
                ]) : null,
                result.snippet ? h('p', {
                    class: 'mt-0.5 font-serif text-sm leading-snug text-slate-600 dark:text-slate-400 ' + (hasTitle ? 'line-clamp-1' : 'line-clamp-2 text-[15px] text-slate-800 dark:text-slate-200')
                }, snippetNodes(result.snippet)) : null
            ]);

            var signals = signalParts(result);
            var meta = h('div', { class: 'hidden shrink-0 flex-col items-end gap-1 pt-0.5 font-sans text-[11px] text-slate-500 dark:text-slate-400 sm:flex' }, [
                h('span', { class: 'flex items-center gap-1.5' }, [typeDot(result.type), info.label].concat(result.published_at ? [h('span', { class: 'text-slate-300 dark:text-slate-600', 'aria-hidden': 'true' }, ['·']), formatDate(result.published_at, true)] : [])),
                signals.length ? h('span', { class: 'flex gap-1' }, signals.map(function (sig) {
                    var label = ({ keyword: 'bm25', semantic: 'vec', fuzzy: 'fuzzy' })[sig[0]];
                    return term(label, label + ' ' + sig[1], 'cursor-help rounded bg-slate-200/70 px-1 font-mono text-[10px] text-slate-600 group-aria-selected:bg-white/70 dark:bg-slate-800 dark:text-slate-300 dark:group-aria-selected:bg-slate-700');
                })) : null
            ]);

            return h('li', { role: 'option', 'aria-selected': i === state.selected ? 'true' : 'false', class: 'group' }, [
                h('a', {
                    href: result.url,
                    class: 'flex items-start gap-3 rounded-lg px-3 py-2.5 transition-colors group-aria-selected:bg-slate-200/60 dark:group-aria-selected:bg-slate-800',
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
            }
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
                ? h('span', {}, ['Reranked by ', term('zerank', 'zerank-2', TERM_CLASS + ' font-medium text-slate-700 dark:text-slate-200')])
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
                    class: 'rounded-full border border-slate-300 px-4 py-1.5 text-sm text-slate-600 transition-colors hover:border-slate-500 hover:text-slate-900 dark:border-slate-600 dark:text-slate-300 dark:hover:border-slate-400 dark:hover:text-white',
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
                        ? 'border-slate-800 bg-slate-800 text-white dark:border-slate-200 dark:bg-slate-200 dark:text-slate-900'
                        : 'border-slate-300 bg-white/50 text-slate-700 hover:border-slate-500 dark:border-slate-700 dark:bg-transparent dark:text-slate-300 dark:hover:border-slate-500'),
                    onclick: function () {
                        state.types = active
                            ? state.types.filter(function (t) { return t !== type; })
                            : state.types.concat([type]);
                        search(true);
                    }
                }, [
                    typeDot(type),
                    typeInfo(type).plural,
                    count ? h('span', { class: active ? 'text-slate-300 dark:text-slate-600' : 'text-slate-400 dark:text-slate-500' }, [String(count)]) : null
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
                h('div', { class: 'float-right ml-4 mt-1 sm:hidden' }, [image(result.image_url, 'aspect-square w-20 rounded-md object-cover shadow-sm ring-1 ring-black/5')]),
                p
            ]);
        }

        function renderAtomText(result, resp) {
            var d = new Date(result.published_at);
            var date = isNaN(d) ? '' : d.getUTCFullYear() + ' / ' + d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });

            return h('div', { class: 'min-w-0 flex-1' }, [
                h('div', { class: 'flex items-center gap-2 font-sans text-[11px]' }, [
                    typeDot(result.type),
                    h('span', { class: 'font-medium uppercase tracking-wider text-slate-500 dark:text-slate-400' }, [typeInfo(result.type).label]),
                    h('span', { class: 'text-slate-300 dark:text-slate-600', 'aria-hidden': 'true' }, ['/']),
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

            var meta = h('div', { class: 'flex items-center gap-2 font-sans text-[11px] font-medium uppercase tracking-wider text-slate-500 dark:text-slate-400' }, [
                typeDot(result.type),
                info.label,
                result.published_at ? h('span', { class: 'text-slate-300 dark:text-slate-600', 'aria-hidden': 'true' }, ['/']) : null,
                result.published_at ? h('span', { class: 'font-normal' }, [formatDate(result.published_at)]) : null
            ]);

            var text = result.type === 'atom' ? renderAtomText(result, resp) : h('div', { class: 'min-w-0 flex-1' }, [
                meta,
                hasTitle ? h('h2', { class: 'mt-2 font-serif text-[1.4rem] leading-tight text-proseLinks decoration-slate-300 decoration-1 underline-offset-4 group-hover:underline dark:text-proseInvertLinks dark:decoration-slate-600' }, [result.title]) : null,
                result.heading ? h('div', { class: 'mt-1.5 font-sans text-sm text-slate-500 dark:text-slate-400' }, ['§ ' + result.heading]) : null,
                snippetBlock(result, 'mt-2.5', hasTitle
                    ? 'font-serif text-[1.05rem] leading-relaxed text-proseBody dark:text-proseInvertBody ' + (result.type === 'sequence' ? 'line-clamp-6' : 'line-clamp-3')
                    : 'line-clamp-4 font-serif text-[1.15rem] leading-relaxed text-proseLinks decoration-slate-300 decoration-1 underline-offset-4 group-hover:underline dark:text-proseInvertLinks dark:decoration-slate-600'),
                renderResultSignals(result, resp)
            ]);

            // Larger screens show the image beside the whole result. Small
            // screens float it into the snippet instead (see snippetBlock).
            var thumb = result.image_url
                ? h('div', { class: 'hidden shrink-0 self-center sm:block' }, [image(result.image_url, 'aspect-square w-36 rounded-lg object-cover shadow-sm ring-1 ring-black/5 md:w-40')])
                : null;

            return h('li', {}, [
                resultCard(result.url,
                    'group -mx-4 flex cursor-pointer gap-6 rounded-xl px-4 py-6 transition-colors hover:bg-white/70 focus-visible:bg-white/70 focus-visible:outline-none dark:hover:bg-slate-900/50 dark:focus-visible:bg-slate-900/50 md:-mx-6 md:px-6',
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

            return h('div', { class: 'mt-3 flex flex-wrap gap-x-4 gap-y-1 font-sans text-[11px] text-slate-400 dark:text-slate-500' }, items.map(function (item) {
                return h('span', {}, [term(item[0], item[0]), ' ', h('span', { class: 'font-mono text-slate-600 dark:text-slate-400' }, [item[1]])]);
            }));
        }

        function renderStatsPanel(resp) {
            clear(statsPanel);
            if (!resp) {
                statsPanel.classList.add('hidden');
                return;
            }
            statsPanel.classList.remove('hidden');

            statsPanel.appendChild(h('div', {}, [
                h('div', { class: 'border-y border-slate-300 dark:border-slate-700' }, [statsGrid(resp, false)]),
                h('details', { class: 'group/query mt-3 px-2' }, [
                    // A custom marker, since the native one's spacing can't be styled
                    // consistently across browsers.
                    h('summary', { class: 'flex cursor-pointer select-none list-none items-center gap-[7px] font-sans text-[11px] font-semibold uppercase tracking-[0.12em] text-slate-500 hover:text-slate-900 dark:text-slate-400 dark:hover:text-slate-200 [&::-webkit-details-marker]:hidden' }, [
                        h('span', { class: 'text-[9px] transition-transform group-open/query:rotate-90', 'aria-hidden': 'true' }, ['▶']),
                        'Turbopuffer query'
                    ]),
                    h('pre', { class: 'mt-3 max-h-[32rem] overflow-auto border-l-2 border-slate-300 py-1 pl-4 font-mono text-[11px] leading-[1.45] text-slate-700 dark:border-slate-600 dark:text-slate-300' }, [
                        compactJSON(resp.request)
                    ])
                ])
            ]));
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

    // Shortcut hints default to the Mac glyph; show Ctrl elsewhere.
    if (!IS_MAC) {
        document.querySelectorAll('[data-search-shortcut]').forEach(function (el) { el.textContent = 'Ctrl K'; });
    }

    // Lets a link like /fragments#search open the popup on load.
    if (window.location.hash === '#search' && !page) modal.open();
})();
