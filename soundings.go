package main

import (
	"html"
	"html/template"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/brandur/sorg/internal/newsletter"
	"github.com/brandur/sorg/internal/templatefuncs"
)

const (
	// soundingsNumRecent is how many recent pieces of any kind /soundings opens
	// with before it goes on to articles only.
	soundingsNumRecent = 8

	// soundingsNumSurface is how many of those are beside the top of the reef,
	// which on a phone is how many come before it.
	soundingsNumSurface = 3

	// soundingsHookLen is about how long hooks are, for what doesn't have one. Those
	// end with a whole sentence if there's one that leaves at least the minimum.
	soundingsHookLen    = 200
	soundingsHookMinLen = 60

	// Open water left above a piece for each day that passed between it and the
	// next one, in rems, and the most that there can be.
	soundingsGapMax    = 44.0
	soundingsGapPerDay = 0.065
)

// soundings is the archive as /soundings shows it, where depth is time.
type soundings struct {
	soundingsGauge

	Stretches []*soundingsStretch
}

// soundingsGauge is the years beside a page (views/_soundings_gauge.tmpl.html).
type soundingsGauge struct {
	NewestYear int
	OldestYear int

	// Years has every year from newest to oldest, including those that
	// nothing was written in.
	Years []*soundingsYear
}

// newSoundingsGauge makes a gauge from the years that something was written in,
// newest first, each of which has an ID on the page that starts with prefix.
func newSoundingsGauge(years []int, prefix string) soundingsGauge {
	if len(years) == 0 {
		return soundingsGauge{}
	}

	gauge := soundingsGauge{NewestYear: years[0], OldestYear: years[len(years)-1]}
	for year := gauge.NewestYear; year >= gauge.OldestYear; year-- {
		i := slices.IndexFunc(years, func(y int) bool { return y <= year })
		gauge.Years = append(gauge.Years, &soundingsYear{Anchor: prefix + strconv.Itoa(years[i]), Year: year})
	}
	return gauge
}

type soundingsEntry struct {
	*recentWriting

	// Anchor is the ID of the first piece in each year, like "y2015".
	Anchor string

	// Gap is the open water above it in rems.
	Gap float64

	// LocalPublishedAt is when it was published in the site's own time zone, so
	// that it's in the same year as its date says.
	LocalPublishedAt time.Time
}

// soundingsStretch is a run of pieces with a scene that it's seen with. Scenes
// are beside their stretch, or after it on a phone.
type soundingsStretch struct {
	Entries []*soundingsEntry
	Scene   string
}

type soundingsYear struct {
	// Anchor is where the gauge goes for the year. For one that nothing was
	// written in, it's the next older piece.
	Anchor string

	Year int
}

// newSoundings puts together /soundings: recent pieces of every kind, then
// every older article back to the first. writings should be all of them from
// newest to oldest, without drafts.
func newSoundings(writings []recentWriting, sequences []*SequenceEntry) *soundings {
	all := slices.Clone(writings)
	for _, s := range sequences {
		all = append(all, recentWriting{
			Hook:        soundingsSequenceHook(s),
			Kind:        "sequence " + s.Slug,
			KindURL:     "/sequences",
			PublishedAt: s.PublishedAt,
			Title:       s.Title,
			URL:         "/sequences/" + s.Slug,
		})
	}
	slices.SortStableFunc(all, func(a, b recentWriting) int {
		return b.PublishedAt.Compare(a.PublishedAt)
	})

	var entries []*soundingsEntry
	for i := range all {
		if i >= soundingsNumRecent && all[i].Kind != "article" {
			continue
		}

		entry := &soundingsEntry{
			LocalPublishedAt: all[i].PublishedAt.In(templatefuncs.LocalLocation),
			recentWriting:    &all[i],
		}
		// Nothing on the page is set as code, so code in a title loses its
		// backticks after they've protected any quotes in it.
		entry.Title = strings.ReplaceAll(templatefuncs.SmartQuotes(entry.Title), "`", "")
		if len(entries) > 0 {
			newer := entries[len(entries)-1]
			days := newer.PublishedAt.Sub(entry.PublishedAt).Hours() / 24
			entry.Gap = math.Round(min(days*soundingsGapPerDay, soundingsGapMax)*100) / 100
		}
		if len(entries) == 0 || entries[len(entries)-1].LocalPublishedAt.Year() != entry.LocalPublishedAt.Year() {
			entry.Anchor = entry.LocalPublishedAt.Format("y2006")
		}
		entries = append(entries, entry)
	}

	s := &soundings{Stretches: soundingsStretches(entries)}
	if len(entries) == 0 {
		return s
	}

	var years []int
	for _, entry := range entries {
		if entry.Anchor != "" {
			years = append(years, entry.LocalPublishedAt.Year())
		}
	}
	s.soundingsGauge = newSoundingsGauge(years, "y")

	return s
}

// soundingsStretches divides pieces up by scene. The reef is beside the recent
// ones, the whales go by in the longest silence in the archive, the squid is
// halfway from there to the bottom, other jellyfish drift far off after that, and the
// largest one is over the last few.
func soundingsStretches(entries []*soundingsEntry) []*soundingsStretch {
	const numAbyss = 5

	var (
		numRecent = min(soundingsNumRecent, len(entries))
		abyss     = max(numRecent, len(entries)-numAbyss)
		longest   time.Duration
		whales    = numRecent
	)
	for i := max(numRecent, 1); i < abyss; i++ {
		// Not by gap, which more than one silence can have the most of.
		if silence := entries[i-1].PublishedAt.Sub(entries[i].PublishedAt); silence > longest {
			longest, whales = silence, i
		}
	}

	var (
		ends = []struct {
			end   int
			scene string
		}{
			{min(soundingsNumSurface, numRecent), "reef"},
			{numRecent, "wall"},
			{whales, "whales"},
			{(whales + abyss) / 2, "squid"},
			{abyss, "drifters"},
			{len(entries), "jellyfish"},
		}
		start     int
		stretches []*soundingsStretch
	)
	stretches = make([]*soundingsStretch, len(ends))
	for i, stretch := range ends {
		stretches[i] = &soundingsStretch{
			Entries: entries[start:stretch.end],
			Scene:   stretch.scene,
		}
		start = stretch.end
	}
	return stretches
}

// soundingsSequenceHook is how a sequence starts, since they don't have hooks.
func soundingsSequenceHook(s *SequenceEntry) template.HTML {
	first, _, _ := strings.Cut(string(s.DescriptionHTML), "</p>")
	hook := featherExcerpt(template.HTML(first), soundingsHookLen)
	if strings.HasSuffix(hook, "…") {
		if i := strings.LastIndex(hook, ". "); i >= soundingsHookMinLen {
			hook = hook[:i+1]
		}
	}
	return template.HTML(html.EscapeString(hook))
}

// soundingsNanoglyphs names issues of Nanoglyph the way that /soundings does,
// with their number beside the date instead of in the title.
func soundingsNanoglyphs(writings []recentWriting, issues []*newsletter.Issue) []recentWriting {
	byURL := make(map[string]*newsletter.Issue, len(issues))
	for _, issue := range issues {
		byURL["/nanoglyphs/"+issue.Slug] = issue
	}

	writings = slices.Clone(writings)
	for i := range writings {
		if issue, ok := byURL[writings[i].URL]; ok {
			writings[i].Kind = "nanoglyph " + issue.Number
			writings[i].Title = issue.Title
		}
	}
	return writings
}
