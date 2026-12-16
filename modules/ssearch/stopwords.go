package ssearch

import (
	"strings"
	"unicode"
)

// stopwords is a list of common English words. Turbopuffer drops these when
// scoring BM25 (the schema sets remove_stopwords), but token filters like
// ContainsAnyToken still match them, so a filter on "why do microservices
// hurt" would match nearly every document on "why" and "do". They're stripped
// from the query before it's used in a filter.
var stopwords = func() map[string]bool {
	m := make(map[string]bool)
	for w := range strings.FieldsSeq(`
		a about above after again against all am an and any are aren't as at
		be because been before being below between both but by can can't
		cannot could couldn't did didn't do does doesn't doing don't down
		during each few for from further had hadn't has hasn't have haven't
		having he he'd he'll he's her here here's hers herself him himself
		his how how's i i'd i'll i'm i've if in into is isn't it it's its
		itself let's me more most mustn't my myself no nor not of off on once
		only or other ought our ours ourselves out over own same shan't she
		she'd she'll she's should shouldn't so some such than that that's the
		their theirs them themselves then there there's these they they'd
		they'll they're they've this those through to too under until up very
		was wasn't we we'd we'll we're we've were weren't what what's when
		when's where where's which while who who's whom why why's with won't
		would wouldn't you you'd you'll you're you've your yours yourself
		yourselves`) {
		m[w] = true
	}
	return m
}()

// contentTokens returns the words of a query that aren't stopwords, joined
// back into a string. The last word is kept even if it's a stopword because
// with search-as-you-type it may be a prefix of a word still being typed
// ("post" on the way to "postgres").
func contentTokens(query string) string {
	words := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '\''
	})

	var kept []string
	for i, w := range words {
		if !stopwords[w] || i == len(words)-1 && !strings.HasSuffix(query, " ") && len(w) > 2 {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
}
