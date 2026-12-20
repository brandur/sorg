package squantified

import (
	"strconv"
	"testing"
	"time"

	assert "github.com/stretchr/testify/require"
)

func TestCombineAuthors(t *testing.T) {
	assert.Equal(t,
		"Alex",
		combineAuthors([]*ReadingAuthor{
			{Name: "Alex"},
		}),
	)

	assert.Equal(t,
		"Alex & Kate",
		combineAuthors([]*ReadingAuthor{
			{Name: "Alex"},
			{Name: "Kate"},
		}),
	)

	assert.Equal(t,
		"Alex, Kate & Scan",
		combineAuthors([]*ReadingAuthor{
			{Name: "Alex"},
			{Name: "Kate"},
			{Name: "Scan"},
		}),
	)

	assert.Equal(t,
		"Alex, Kate, Scan & Will",
		combineAuthors([]*ReadingAuthor{
			{Name: "Alex"},
			{Name: "Kate"},
			{Name: "Scan"},
			{Name: "Will"},
		}),
	)
}

func TestRenderTweet(t *testing.T) {
	// short link
	assert.Equal(t,
		`<p><a href="https://example.com" rel="nofollow">example.com</a></p>`,
		string(tweetTextToHTML(&Tweet{Text: `https://example.com`})),
	)

	// link with whitespace and newlines
	assert.Equal(t, `<p>`+
		`content`+
		`</p><p>`+
		`<a href="https://example.com" rel="nofollow">example.com</a>`+
		`</p><p>`+
		`end`+
		`</p>`,
		string(tweetTextToHTML(&Tweet{Text: `content

https://example.com

end`})),
	)

	// long link
	assert.Equal(t,
		`<p><a href="https://example.com/path/to/more/great/stuff/and/this/is/even/longer/now" `+
			`rel="nofollow">example.com/path/to/more/great/stuff/and/this/is/e&hellip;</a></p>`,
		string(tweetTextToHTML(&Tweet{Text: `https://example.com/path/to/more/great/stuff/and/this/is/even/longer/now`})),
	)

	// TODO: This needs fixing.
	/*
		// long with special characters
		assert.Equal(t,
			`<p><a href="https://example.com/w/Film_(2005)" rel="nofollow">example.com/w/Film_(2005)</a>.</p>`,
			string(tweetTextToHTML(&Tweet{Text: `https://example.com/w/Film_(2005).`})),
		)

		assert.Equal(t,
			`<p>(in quotes <a href="https://example.com/w/Film_(2005)" rel="nofollow">example.com/w/Film_(2005)</a>).</p>`,
			string(tweetTextToHTML(&Tweet{Text: `(in quotes https://example.com/w/Film_(2005)).`})),
		)
	*/

	// with trailing parenthesis
	assert.Equal(t,
		`<p>(in quotes <a href="https://example.com/" rel="nofollow">example.com/</a>).</p>`,
		string(tweetTextToHTML(&Tweet{Text: `(in quotes https://example.com/).`})),
	)

	// with trailing dot and parenthesis
	assert.Equal(t,
		`<p>(in quotes <a href="https://example.com/" rel="nofollow">example.com/</a>.)</p>`,
		string(tweetTextToHTML(&Tweet{Text: `(in quotes https://example.com/.)`})),
	)

	// html inclued in tweet
	assert.Equal(t,
		`<p>not a &lt;video&gt; tag</p>`,
		string(tweetTextToHTML(&Tweet{Text: `not a <video> tag`})),
	)

	// tag
	assert.Equal(t,
		`<p><a href="https://search.twitter.com/search?q=mix11" rel="nofollow">#mix11</a></p>`,
		string(tweetTextToHTML(&Tweet{Text: `#mix11`})),
	)

	// tag floating with space
	assert.Equal(t,
		`<p> <a href="https://search.twitter.com/search?q=mix11" rel="nofollow">#mix11</a> </p>`,
		string(tweetTextToHTML(&Tweet{Text: ` #mix11 `})),
	)

	// tag in parenthesis
	assert.Equal(t,
		`<p>(<a href="https://search.twitter.com/search?q=mix11" rel="nofollow">#mix11</a>)</p>`,
		string(tweetTextToHTML(&Tweet{Text: `(#mix11)`})),
	)

	// HTML entities with a pound should not be tags
	assert.Equal(t,
		`<p>&amp;#39;</p>`,
		string(tweetTextToHTML(&Tweet{Text: `&#39;`})),
	)

	// user
	assert.Equal(t,
		`<p><a href="https://www.twitter.com/brandur" rel="nofollow">@brandur</a></p>`,
		string(tweetTextToHTML(&Tweet{Text: `@brandur`})),
	)
}

func TestGetTwitterByMonth(t *testing.T) {
	assert.Nil(t, GetTwitterByMonth(nil))

	// Newest first, like the data file. March has no tweets, and the April
	// tweet is in April in UTC though not in its own time zone.
	counts := GetTwitterByMonth([]*Tweet{
		{CreatedAt: time.Date(2024, 3, 31, 22, 0, 0, 0, time.FixedZone("EDT", -4*60*60))},
		{CreatedAt: time.Date(2024, 2, 20, 12, 0, 0, 0, time.UTC)},
		{CreatedAt: time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)},
		{CreatedAt: time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)},
	})

	got := make([]string, 0, len(counts))
	for _, c := range counts {
		got = append(got, c.Month.Format("2006-01-02")+"="+strconv.Itoa(c.Count))
	}
	assert.Equal(t, []string{"2024-01-01=2", "2024-02-01=1", "2024-03-01=0", "2024-04-01=1"}, got)
}
