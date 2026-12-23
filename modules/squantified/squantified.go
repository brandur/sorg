package squantified

import (
	"crypto/sha256"
	"encoding"
	"encoding/base64"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/brandur/modulir"
	"github.com/brandur/modulir/modules/mmarkdown"
	"github.com/brandur/modulir/modules/mtoml"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Public
//
//
//
//////////////////////////////////////////////////////////////////////////////

// ReadTwitterData reads Twitter data from a TOML data file and does a little
// bit of post-processing to add some convenience properties and an HTML
// rendering of each tweet.
func ReadTwitterData(c *modulir.Context, source string) ([]*Tweet, error) {
	var tweetDB TweetDB

	err := retryOnce(c, func() error {
		return mtoml.ParseFile(c, source, &tweetDB)
	})
	if err != nil {
		return nil, err
	}

	for _, tweet := range tweetDB.Tweets {
		if tweet.Entities != nil {
			for _, media := range tweet.Entities.Medias {
				if media.Type == "photo" {
					// Hot-linked original Twitter version of photos (i.e. not
					// the one we download and cache locally)
					//
					// tweet.ImageURLs = append(tweet.ImageURLs, media.URL)

					ext := filepath.Ext(media.URL)
					tweet.Images = append(tweet.Images, TweetImage{
						Height:    media.Height,
						URL:       fmt.Sprintf("/photographs/twitter/%v-%v%s", tweet.ID, media.ID, ext),
						URLRetina: fmt.Sprintf("/photographs/twitter/%v-%v@2x%s", tweet.ID, media.ID, ext),
						Width:     media.Width,
					})
				}
			}
		}

		if tweet.Reply != nil || strings.HasPrefix(tweet.Text, "@") {
			tweet.ReplyOrMention = true
		}

		tweet.TextHTML = tweetTextToHTML(tweet)
	}

	groupThreads(tweetDB.Tweets)

	return tweetDB.Tweets, nil
}

// twitterUser is the account whose tweets these are.
const twitterUser = "brandur"

// groupThreads attaches each reply to one of our own tweets to the first tweet
// of its thread, so the thread can be shown together. Tweets are newest first.
func groupThreads(tweets []*Tweet) {
	byID := make(map[int64]*Tweet, len(tweets))
	for _, tweet := range tweets {
		byID[tweet.ID] = tweet
	}

	// Oldest first, so a tweet's parent is placed in its thread before it is.
	for i := len(tweets) - 1; i >= 0; i-- {
		tweet := tweets[i]
		if tweet.Reply == nil || !strings.EqualFold(tweet.Reply.User, twitterUser) {
			continue
		}

		parent, ok := byID[tweet.Reply.StatusID]
		if !ok {
			continue
		}

		root := parent
		if parent.ThreadRoot != nil {
			root = parent.ThreadRoot
		}

		tweet.ThreadRoot = root
		root.Thread = append(root.Thread, tweet)
	}
}

// TimelineTweets returns the tweets to list on their own: everything but
// tweets that continue a thread, which are shown with the thread's first
// tweet, and without replies unless withReplies is set.
func TimelineTweets(tweets []*Tweet, withReplies bool) []*Tweet {
	timeline := make([]*Tweet, 0, len(tweets))
	for _, tweet := range tweets {
		if tweet.ThreadRoot != nil || (!withReplies && tweet.ReplyOrMention) {
			continue
		}
		timeline = append(timeline, tweet)
	}
	return timeline
}

// WithThreads returns the given tweets along with the rest of their threads.
func WithThreads(tweets []*Tweet) []*Tweet {
	all := make([]*Tweet, 0, len(tweets))
	for _, tweet := range tweets {
		all = append(all, tweet)
		all = append(all, tweet.Thread...)
	}
	return all
}

// TopTweetsByYear returns up to perYear of the given tweets from each year
// with the most likes, most liked first, leaving out tweets with fewer than
// minLikes, and retweets. Years are newest first, each with its tweets in a single
// TweetMonth.
func TopTweetsByYear(tweets []*Tweet, perYear, minLikes int) []*TweetYear {
	var years []*TweetYear
	for _, year := range GroupTwitterByYearAndMonth(tweets) {
		var candidates []*Tweet
		for _, month := range year.Months {
			for _, tweet := range month.Tweets {
				// A retweet's likes are the original's, not ours.
				if tweet.Retweet == nil && tweet.FavoriteCount >= minLikes {
					candidates = append(candidates, tweet)
				}
			}
		}
		if len(candidates) == 0 {
			continue
		}

		// Stable, so that ties stay newest first.
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].FavoriteCount > candidates[j].FavoriteCount
		})
		if len(candidates) > perYear {
			candidates = candidates[:perYear]
		}

		years = append(years, &TweetYear{
			Year:   year.Year,
			Months: []*TweetMonth{{Tweets: candidates}},
		})
	}
	return years
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private types
//
//
//
//////////////////////////////////////////////////////////////////////////////

//
// Goodreads
//

// Reading is a single Goodreads book stored to a TOML file.
type Reading struct {
	Authors       []*ReadingAuthor `toml:"authors"`
	ID            int              `toml:"id"`
	ISBN          string           `toml:"isbn"`
	ISBN13        string           `toml:"isbn13"`
	NumPages      int              `toml:"num_pages"`
	PublishedYear int              `toml:"published_year"`
	ReadAt        time.Time        `toml:"read_at"`
	Rating        int              `toml:"rating"`
	Review        string           `toml:"review"`
	ReviewHTML    template.HTML    `toml:"-"`
	ReviewID      int              `toml:"review_id"`
	Title         string           `toml:"title"`

	// AuthorsDisplay is just the names of all authors combined together for
	// display on a page.
	AuthorsDisplay string `toml:"-"`
}

// ReadingAuthor is a single Goodreads author stored to a TOML file.
type ReadingAuthor struct {
	ID   int    `toml:"id"`
	Name string `toml:"name"`
}

// Verifies interface compliance.
var _ encoding.TextUnmarshaler = &ReadingAuthor{}

// UnmarshalText only kicks in if the author value is a single string. Otherwise
// the full object is unmarshaled into the struct.
func (a *ReadingAuthor) UnmarshalText(data []byte) error {
	a.Name = string(data)
	return nil
}

// ReadingDB is a database of Goodreads readings stored to a TOML file.
type ReadingDB struct {
	Readings []*Reading `toml:"readings"`
}

//
// Twitter
//

// TweetDB is a database of tweets stored to a TOML file.
type TweetDB struct {
	Tweets []*Tweet `toml:"tweets"`
}

// Tweet is a single tweet stored to a TOML file.
type Tweet struct {
	CreatedAt     time.Time      `toml:"created_at"`
	Entities      *TweetEntities `toml:"entities"`
	FavoriteCount int            `toml:"favorite_count"`
	ID            int64          `toml:"id"`
	Reply         *TweetReply    `toml:"reply"`
	Retweet       *TweetRetweet  `toml:"retweet"`
	RetweetCount  int            `toml:"retweet_count"`
	Text          string         `toml:"text"`

	// Images are the URLs of all images associated with a given tweet, if
	// any.
	Images []TweetImage `toml:"-"`

	// ReplyOrMention is assigned to tweets which are either a direct mention
	// or reply, and which therefore don't go in the main timeline. It gives us
	// an easy way to access this information from a template.
	ReplyOrMention bool `toml:"-"`

	// Thread holds our own replies continuing a thread this tweet starts,
	// oldest first. ThreadRoot is set on those replies, pointing back to the
	// thread's first tweet.
	Thread     []*Tweet `toml:"-"`
	ThreadRoot *Tweet   `toml:"-"`

	// TextHTML is Text rendered to HTML using a variety of special Twitter
	// rules. It's rendered once and added to the struct so that it can be
	// reused across multiple pages.
	TextHTML template.HTML `toml:"-"`
}

// Permalink is the tweet's link on this site: on the main timeline, or for
// replies, the page including replies. Tweets continuing a thread are on the
// same page as its first tweet.
func (t *Tweet) Permalink() string {
	page := t
	if t.ThreadRoot != nil {
		page = t.ThreadRoot
	}

	if page.ReplyOrMention {
		return fmt.Sprintf("/twitter/with-replies#t-%d", t.ID)
	}
	return fmt.Sprintf("/twitter#t-%d", t.ID)
}

// XURL is the tweet's address on X.
func (t *Tweet) XURL() string {
	return fmt.Sprintf("https://x.com/%s/status/%d", twitterUser, t.ID)
}

// TweetEntities contains various multimedia entries that may be contained in a
// tweet.
type TweetEntities struct {
	Medias       []*TweetEntitiesMedia       `toml:"medias"`
	URLs         []*TweetEntitiesURL         `toml:"urls"`
	UserMentions []*TweetEntitiesUserMention `toml:"user_mentions"`
}

// TweetEntitiesMedia is an image or video stored in a tweet.
type TweetEntitiesMedia struct {
	ID   int64  `toml:"id"`
	Type string `toml:"type"`
	URL  string `toml:"url"`

	// Height and Width are the original's dimensions in pixels, or zero if
	// unknown. Resized copies keep its aspect ratio.
	Height int `toml:"height"`
	Width  int `toml:"width"`

	// Internal
	ext string `toml:"-"`
}

type TweetImage struct {
	Height    int
	URL       string
	URLRetina string
	Width     int
}

const (
	// Tweet photos are shown at most this large in CSS pixels (the smaller
	// resized copy is 550 wide), so a tall photo doesn't take over the page.
	tweetImageMaxHeight = 480
	tweetImageMaxWidth  = 550
)

// DisplaySize is the size to show the image at: its aspect ratio, fit within
// tweetImageMaxWidth by tweetImageMaxHeight. It's zero if the image's size is
// unknown.
func (i TweetImage) DisplaySize() (int, int) {
	if i.Width <= 0 || i.Height <= 0 {
		return 0, 0
	}

	width := tweetImageMaxWidth
	height := (i.Height*width + i.Width/2) / i.Width
	if height > tweetImageMaxHeight {
		height = tweetImageMaxHeight
		width = (i.Width*height + i.Height/2) / i.Height
	}
	return width, height
}

// DisplayWidth and DisplayHeight are DisplaySize's two parts, for templates.
func (i TweetImage) DisplayWidth() int {
	w, _ := i.DisplaySize()
	return w
}

func (i TweetImage) DisplayHeight() int {
	_, h := i.DisplaySize()
	return h
}

func extCanonical(originalURL string) string {
	u, err := url.Parse(originalURL)
	if err != nil {
		panic(err)
	}

	return strings.ToLower(filepath.Ext(u.Path))
}

func (p *TweetEntitiesMedia) OriginalExt() string {
	if p.ext != "" {
		return p.ext
	}

	p.ext = extCanonical(p.URL)
	return p.ext
}

// TweetEntitiesURL is a URL referenced in a tweet.
type TweetEntitiesURL struct {
	DisplayURL  string `toml:"display_url"`
	ExpandedURL string `toml:"expanded_url"`
	URL         string `toml:"url"`
}

// TweetEntitiesUserMention is another user being mentioned in a tweet.
type TweetEntitiesUserMention struct {
	User   string `toml:"user"`
	UserID int64  `toml:"user_id"`
}

// TweetReply is populated with reply information for when a tweet is a reply.
type TweetReply struct {
	StatusID int64  `toml:"status_id"`
	User     string `toml:"user"`
	UserID   int64  `toml:"user_id"`
}

// TweetRetweet is populated with retweet information for when a tweet is a
// retweet.
type TweetRetweet struct {
	StatusID int64  `toml:"status_id"`
	User     string `toml:"user"`
	UserID   int64  `toml:"user_id"`
}

// TweetMonth holds a collection of tweets grouped by year.
type TweetMonth struct {
	Month  time.Month
	Tweets []*Tweet
}

// TweetYear holds a collection of tweetMonths grouped by year.
type TweetYear struct {
	Year   int
	Months []*TweetMonth
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private functions
//
//
//
//////////////////////////////////////////////////////////////////////////////

func combineAuthors(authors []*ReadingAuthor) string {
	if len(authors) == 0 {
		return ""
	}

	if len(authors) == 1 {
		return authors[0].Name
	}

	var authorsSB strings.Builder

	for i, author := range authors {
		if i == len(authors)-1 {
			authorsSB.WriteString(" & ")
		} else if i > 0 {
			authorsSB.WriteString(", ")
		}

		authorsSB.WriteString(author.Name)
	}

	return authorsSB.String()
}

func GetReadingsData(c *modulir.Context, target string) ([]*Reading, error) {
	var readingDB ReadingDB

	err := retryOnce(c, func() error {
		return mtoml.ParseFile(c, target, &readingDB)
	})
	if err != nil {
		return nil, err
	}

	// Sort in reverse chronological order. Books should be roughly sorted
	// like this already, but they're sorted by review ID, which may be out
	// of order compared to the read date.
	sort.Slice(readingDB.Readings, func(i, j int) bool {
		return readingDB.Readings[i].ReadAt.After(readingDB.Readings[j].ReadAt)
	})

	for _, reading := range readingDB.Readings {
		reading.AuthorsDisplay = combineAuthors(reading.Authors)

		// Empty reviews written before 2020. These are poorly written (more
		// than usual even) and often contained spoilers since I used them like
		// notes.
		if reading.ReadAt.Year() < 2020 {
			reading.Review = ""
		} else {
			reading.ReviewHTML = template.HTML(string(mmarkdown.Render(c, []byte(reading.Review))))
		}
	}

	return readingDB.Readings, nil
}

type TweetMonthCount struct {
	Count int       `json:"count"`
	Month time.Time `json:"month"`
}

// GetTwitterByMonth counts tweets by calendar month (UTC), oldest first. Every
// month from the first tweet's to the last's is included, with a count of zero
// for months without tweets, so that a chart shows the gaps.
func GetTwitterByMonth(tweets []*Tweet) []*TweetMonthCount {
	if len(tweets) < 1 {
		return nil
	}

	monthOf := func(t time.Time) time.Time {
		t = t.UTC()
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}

	counts := make(map[time.Time]int)
	first, last := monthOf(tweets[0].CreatedAt), monthOf(tweets[0].CreatedAt)
	for _, tweet := range tweets {
		month := monthOf(tweet.CreatedAt)
		counts[month]++

		if month.Before(first) {
			first = month
		}
		if month.After(last) {
			last = month
		}
	}

	var allCounts []*TweetMonthCount
	for month := first; !month.After(last); month = month.AddDate(0, 1, 0) {
		allCounts = append(allCounts, &TweetMonthCount{Count: counts[month], Month: month})
	}

	return allCounts
}

func GroupTwitterByYearAndMonth(tweets []*Tweet) []*TweetYear {
	var month *TweetMonth
	var year *TweetYear
	var years []*TweetYear

	for _, tweet := range tweets {
		if year == nil || year.Year != tweet.CreatedAt.Year() {
			year = &TweetYear{tweet.CreatedAt.Year(), nil}
			years = append(years, year)
			month = nil
		}

		if month == nil || month.Month != tweet.CreatedAt.Month() {
			month = &TweetMonth{tweet.CreatedAt.Month(), nil}
			year.Months = append(year.Months, month)
		}

		month.Tweets = append(month.Tweets, tweet)
	}

	return years
}

// Data files (especially Twitter's) can be quite large, and if we having
// something like Vim writing to one, our file watcher may notice the change
// before Vim is finished its write. This causes ioutil to read only a
// partially written file, and the TOML unmarshal below it to subsequently
// fail.
//
// Do some hacky protection against this by retrying once when we encounter an
// error. The process of trying to decode TOML the first time should take
// easily enough time to let Vim finish writing, so we'll pick up the full file
// on the second pass.
//
// Note that this only ever a problem on incremental rebuilds and will never be
// needed otherwise.
func retryOnce(c *modulir.Context, f func() error) error {
	var err error
	for range 2 {
		err = f()
		if err != nil {
			c.Log.Errorf("Errored, but retrying once: %v", err)
			continue
		}
		break
	}
	return err
}

// Match a t.co shortlink at the end of a tweet. These tend to be added by
// Twitter for tweets with media embeds, and aren't really needed for anything
// as the media is already embedded inline.
var endTcoShortLinkRE = regexp.MustCompile(` https://t\.co/\w{5,}$`)

// Matches links in a tweet (like protocol://link).
//
// Note that the last character isn't allowed to match a few extra characters
// in case the link was wrapped in parenthesis, ended a sentence, or the like.
var linkRE = regexp.MustCompile(`(^|[\n ])([\w]+?:\/\/[\w]+[^ "\n\r\t< ]*[^ "\n\r\t<. )])`)

// Matches tags in a tweet (like #mix11).
var tagRE = regexp.MustCompile(`([\s\(]|^)#(\w+)([\s\)]|$)`)

// Matches a blank line (two or more newlines, possibly with whitespace
// between them), which separates paragraphs in a tweet.
var paragraphBreakRE = regexp.MustCompile(`\n[ \t]*\n\s*`)

// Matches users in a tweet (like #brandur).
var userRE = regexp.MustCompile(`@(\w+)`)

func tweetTextToHTML(tweet *Tweet) template.HTML {
	content := tweet.Text
	tagMap := make(map[string]string)

	// When tweet media is embedded, Twitter adds one last shortlink back to
	// the original tweet, which we prune here.
	if tweet.Entities != nil && tweet.Entities.Medias != nil {
		content = endTcoShortLinkRE.ReplaceAllString(content, "")
	}

	urlEntitiesMap := make(map[string]*TweetEntitiesURL)
	if tweet.Entities != nil && tweet.Entities.URLs != nil {
		for _, urlEntity := range tweet.Entities.URLs {
			urlEntitiesMap[urlEntity.URL] = urlEntity
		}
	}

	// links like protocol://link
	content = linkRE.ReplaceAllStringFunc(content, func(link string) string {
		matches := linkRE.FindStringSubmatch(link)

		// fmt.Printf("matches = %+v (len %v)\n", matches, len(matches))

		var display string
		whitespace := matches[1]
		href := matches[2]

		// Twitter ships URL entity information from its API. Use it if
		// available to produce a shortened "display" URL and the original
		// expanded URL. Otherwise, just do our own version of it.
		if urlEntity, ok := urlEntitiesMap[href]; ok {
			display = urlEntity.DisplayURL
			href = urlEntity.ExpandedURL
		} else {
			display = href
			display = strings.TrimPrefix(display, "http://")
			display = strings.TrimPrefix(display, "https://")
			if len(display) > 50 {
				display = display[0:50] + "&hellip;"
			}
		}

		// replace with tags so links don't interfere with subsequent rules
		sum := sha256.Sum224([]byte(href))
		tag := base64.URLEncoding.EncodeToString(sum[:])
		tagMap[tag] = fmt.Sprintf(`<a href="%s" rel="nofollow">%s</a>`, href, display)

		// make sure to preserve whitespace before the inserted tag
		return whitespace + tag
	})

	// URL escape (so HTML etc. isn't rendered)
	content = html.EscapeString(content)

	// user links (like @brandur)
	content = userRE.ReplaceAllString(content,
		`<a href="https://www.twitter.com/$1" rel="nofollow">@$1</a>`)

	// hash tag search (like #mix11) -- note like anyone would never use one of
	// these, lol
	content = tagRE.ReplaceAllString(content,
		`$1<a href="https://search.twitter.com/search?q=$2" rel="nofollow">#$2</a>$3`)

	// replace the stand-in tags for links generated earlier
	for tag, link := range tagMap {
		content = strings.ReplaceAll(content, tag, link)
	}

	// a blank line separates paragraphs, and a single newline is a line break
	content = paragraphBreakRE.ReplaceAllString(content, `</p><p>`)
	content = strings.ReplaceAll(content, "\n", `<br>`)
	content = `<p>` + content + `</p>`

	return template.HTML(content)
}
