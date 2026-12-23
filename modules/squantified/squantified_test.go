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

	// a single newline is a line break, and several blank lines are one
	// paragraph break
	assert.Equal(t, `<p>one<br>two</p><p>three</p>`,
		string(tweetTextToHTML(&Tweet{Text: "one\ntwo\n\n\n\nthree"})),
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

func TestTweetImageDisplaySize(t *testing.T) {
	size := func(w, h int) []int {
		dw, dh := TweetImage{Width: w, Height: h}.DisplaySize()
		return []int{dw, dh}
	}

	assert.Equal(t, []int{550, 413}, size(2048, 1536)) // landscape: full width
	assert.Equal(t, []int{360, 480}, size(1536, 2048)) // portrait: capped height
	assert.Equal(t, []int{0, 0}, size(0, 0))           // unknown
}

func TestGroupThreads(t *testing.T) {
	// Newest first, like the data file. 3 and 4 continue 1's thread (4 by
	// replying to 3), 5 replies to someone else, and 2 stands alone.
	tweets := []*Tweet{
		{ID: 5, Reply: &TweetReply{StatusID: 99, User: "someone"}, ReplyOrMention: true},
		{ID: 4, Reply: &TweetReply{StatusID: 3, User: "brandur"}, ReplyOrMention: true},
		{ID: 3, Reply: &TweetReply{StatusID: 1, User: "Brandur"}, ReplyOrMention: true},
		{ID: 2},
		{ID: 1},
	}
	groupThreads(tweets)

	ids := func(ts []*Tweet) []int64 {
		out := make([]int64, 0, len(ts))
		for _, t := range ts {
			out = append(out, t.ID)
		}
		return out
	}

	assert.Equal(t, []int64{3, 4}, ids(tweets[4].Thread))
	assert.Equal(t, tweets[4], tweets[1].ThreadRoot)
	assert.Equal(t, []int64{2, 1}, ids(TimelineTweets(tweets, false)))
	assert.Equal(t, []int64{5, 2, 1}, ids(TimelineTweets(tweets, true)))
	assert.Equal(t, []int64{2, 1, 3, 4}, ids(WithThreads(TimelineTweets(tweets, false))))

	assert.Equal(t, "/twitter#t-4", tweets[1].Permalink())
	assert.Equal(t, "/twitter/with-replies#t-5", tweets[0].Permalink())
}

func TestTopTweetsByYear(t *testing.T) {
	at := func(year int) time.Time { return time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC) }
	tweets := []*Tweet{
		{ID: 6, CreatedAt: at(2024), FavoriteCount: 9, Retweet: &TweetRetweet{User: "someone"}},
		{ID: 5, CreatedAt: at(2024), FavoriteCount: 3},
		{ID: 4, CreatedAt: at(2024), FavoriteCount: 50},
		{ID: 3, CreatedAt: at(2024), FavoriteCount: 7},
		{ID: 2, CreatedAt: at(2024), FavoriteCount: 7},
		{ID: 1, CreatedAt: at(2023), FavoriteCount: 1},
	}

	years := TopTweetsByYear(tweets, 2, 5)
	assert.Len(t, years, 1)
	assert.Equal(t, 2024, years[0].Year)

	ids := make([]int64, 0, len(years[0].Months[0].Tweets))
	for _, t := range years[0].Months[0].Tweets {
		ids = append(ids, t.ID)
	}
	assert.Equal(t, []int64{4, 3}, ids)
}
