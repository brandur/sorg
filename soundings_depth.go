package main

import (
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/templatefuncs"
)

// Outside of /soundings, the same date is still at the same depth, so that the
// water's the same color everywhere. These are about what things on /soundings
// measure, in rems: everything above the newest article, a piece without its
// open water, and the sea floor. They come out within a few percent at any width.
const (
	soundingsDepthAbove = 153.5
	soundingsDepthEntry = 16.0
	soundingsDepthFloor = 48.0
)

// soundingsWater is the color of the water by day and by night at some depths,
// where 0 is the surface and 1 is the sea floor. They're the same as
// --soundings-water in theme_soundings.css, except that its first few are in rems.
var (
	soundingsWaterDay = []soundingsColor{
		{0, 0x17696a},
		{.0094, 0x10565f},
		{.0259, 0x0b4453},
		{.0531, 0x093c50},
		{.24, 0x08334b},
		{.38, 0x062642},
		{.54, 0x051a33},
		{.72, 0x041023},
		{.88, 0x020813},
		{1, 0x01040b},
	}
	soundingsWaterNight = []soundingsColor{
		{0, 0x0a2c40},
		{.0106, 0x072235},
		{.0259, 0x051b2e},
		{.24, 0x05182c},
		{.45, 0x041225},
		{.65, 0x030c1a},
		{.85, 0x020813},
		{1, 0x01040b},
	}
)

// soundingsCreatures are who's met beside something with a date, and how deep each lives
// down to. Those at the same depth take turns (see soundingsDepths.turns).
var soundingsCreatures = []struct {
	depth float64
	names []string
}{
	{.13, []string{"seadragon", "lionfish", "shark", "sunfish", "dancer"}},
	{.42, []string{"whale", "blanket", "thresher", "argonaut", "oarfish"}},
	{.77, []string{"squid", "barreleye", "gulper", "vampire", "ghostshark"}},
	{.91, []string{"lanternfish", "combjelly", "dragonfish"}},
	{1, []string{"jellyfish", "coelacanth", "dumbo"}},
}

type soundingsColor struct {
	depth float64
	rgb   int
}

// soundingsColorAt mixes the colors above and below a depth.
func soundingsColorAt(water []soundingsColor, depth float64) string {
	depth = min(max(depth, 0), 1)
	i := max(slices.IndexFunc(water, func(c soundingsColor) bool { return c.depth >= depth }), 1)
	above, below := water[i-1], water[i]
	along := (depth - above.depth) / (below.depth - above.depth)

	mixed := 0
	for shift := 16; shift >= 0; shift -= 8 {
		a, b := float64(above.rgb>>shift&0xff), float64(below.rgb>>shift&0xff)
		mixed |= int(math.Round(a+(b-a)*along)) << shift
	}
	return fmt.Sprintf("#%06x", mixed)
}

// soundingsDepths knows how deep any date is, from when articles were published.
type soundingsDepths struct {
	dates  []time.Time // newest first
	depths []float64

	// turns is which article or fragment was published at a time, counting up from
	// the first of its kind, so that two in a row at the same depth never have the
	// same creature. They're counted from the oldest so that a new one doesn't
	// change anyone else's.
	turns map[int64]int
}

func newSoundingsDepths(dates []time.Time) *soundingsDepths {
	dates = slices.SortedFunc(slices.Values(dates), func(a, b time.Time) int { return b.Compare(a) })

	var (
		depth  = soundingsDepthAbove
		depths = make([]float64, len(dates))
	)
	for i := range dates {
		if i > 0 {
			days := dates[i-1].Sub(dates[i]).Hours() / 24
			depth += soundingsDepthEntry + min(days*soundingsGapPerDay, soundingsGapMax)
		}
		depths[i] = depth
	}
	for i := range depths {
		depths[i] /= depth + soundingsDepthFloor
	}
	return &soundingsDepths{dates: dates, depths: depths}
}

// readSoundingsDepths reads when articles were published from only their front
// matter, because an article's page needs every other one's date, but they're all
// rendered at the same time.
func readSoundingsDepths(articleSources, fragmentSources []string) (*soundingsDepths, error) {
	read := func(sources []string) ([]time.Time, error) {
		var dates []time.Time
		for _, source := range sources {
			if common.IsDraft(source) {
				continue // like on /soundings
			}

			var published struct {
				PublishedAt time.Time `toml:"published_at"`
			}
			if _, err := fileutil.ParseTOMLFrontmatter(source, &published); err != nil {
				return nil, err
			}
			dates = append(dates, published.PublishedAt)
		}
		return dates, nil
	}

	articles, err := read(articleSources)
	if err != nil {
		return nil, err
	}
	fragments, err := read(fragmentSources)
	if err != nil {
		return nil, err
	}

	depths := newSoundingsDepths(articles)
	depths.turns = soundingsTurns(fragments, articles)
	return depths, nil
}

// soundingsTurns counts up through each list of dates from its oldest.
func soundingsTurns(lists ...[]time.Time) map[int64]int {
	turns := make(map[int64]int)
	for _, dates := range lists {
		for i, date := range slices.SortedFunc(slices.Values(dates), time.Time.Compare) {
			turns[date.Unix()] = i
		}
	}
	return turns
}

// at is how deep a date is, from 0 to 1. Anything newer than the newest article
// is as deep as it is, and likewise for the oldest.
func (d *soundingsDepths) at(date time.Time) float64 {
	if len(d.dates) == 0 {
		return 0
	}

	i := slices.IndexFunc(d.dates, func(t time.Time) bool { return !t.After(date) })
	switch i {
	case -1:
		return d.depths[len(d.depths)-1]
	case 0:
		return d.depths[0]
	}
	along := float64(d.dates[i-1].Sub(date)) / float64(d.dates[i-1].Sub(d.dates[i]))
	return d.depths[i-1] + (d.depths[i]-d.depths[i-1])*along
}

// soundingsPlace is where a page with a date is in the water.
type soundingsPlace struct {
	// Creature is the name of the art of who's there.
	Creature string

	// Days is how many days of water are above it.
	Days int

	// Depth is from 0 to 1.
	Depth float64

	// LocalPublishedAt is like in soundingsEntry.
	LocalPublishedAt time.Time

	// Style has the color of the water, by day and by night.
	Style template.CSS
}

func (d *soundingsDepths) place(publishedAt, now time.Time) *soundingsPlace {
	depth := d.at(publishedAt)

	// It gets a little darker down the page, but it's still the same water.
	gradient := func(water []soundingsColor) string {
		return fmt.Sprintf("linear-gradient(%s, %s 60rem, %s)", soundingsColorAt(water, depth-.02),
			soundingsColorAt(water, depth), soundingsColorAt(water, depth+.03))
	}

	return &soundingsPlace{
		Creature:         d.creature(publishedAt),
		Days:             max(int(now.Sub(publishedAt).Hours()/24), 0),
		Depth:            math.Round(depth*100) / 100,
		LocalPublishedAt: publishedAt.In(templatefuncs.LocalLocation),
		Style:            soundingsStyle(gradient),
	}
}

// creature is who's beside something that was published at a time.
func (d *soundingsDepths) creature(publishedAt time.Time) string {
	depth := d.at(publishedAt)
	for _, creature := range soundingsCreatures {
		if depth <= creature.depth {
			turn, ok := d.turns[publishedAt.Unix()]
			if !ok { // an atom, say, which are by the day
				turn = int(max(publishedAt.Unix(), 0) / (24 * 60 * 60))
			}
			return creature.names[turn%len(creature.names)]
		}
	}
	return ""
}

// soundingsSurvey is what an index page needs: its gauge, and water that's the
// right color beside each year.
type soundingsSurvey struct {
	soundingsGauge

	Style template.CSS
}

// newSoundingsSurvey is for an index of things by year, newest first, whose years'
// headings have IDs like "year_2015".
func newSoundingsSurvey[T any](depths *soundingsDepths, groups []*yearGroup[T], dateOf func(T) time.Time) *soundingsSurvey {
	const headingLines = 2.0 // how tall a year's heading is, next to a line of the list

	var (
		line  float64
		marks []soundingsMark
		years = make([]int, 0, len(groups))
	)
	for _, group := range groups {
		years = append(years, group.Year)
		line += headingLines
		marks = append(marks, soundingsMark{line, depths.at(dateOf(group.Items[0]))})
		line += float64(len(group.Items))
	}
	if len(groups) > 0 {
		items := groups[len(groups)-1].Items
		marks = append(marks, soundingsMark{line, depths.at(dateOf(items[len(items)-1]))})
	}

	return &soundingsSurvey{soundingsGauge: newSoundingsGauge(years, "year_"), Style: soundingsSurveyStyle(marks, line)}
}

// newSoundingsSheets is for /sequences, where the newest entries are at full size, and the
// rest are on a contact sheet for each year, whose frames are in rows of six. They're
// about as tall as these, in pixels.
func newSoundingsSheets(depths *soundingsDepths, entries []*SequenceEntry, sheets []*yearGroup[*SequenceEntry]) *soundingsSurvey {
	const (
		entryHeight = 1300.0
		rowHeight   = 210.0
		rowLen      = 6
		sheetHeight = 400.0 // without its rows
	)

	var (
		line  float64
		marks = make([]soundingsMark, 0, len(entries)+len(sheets))
	)
	for _, entry := range entries {
		marks = append(marks, soundingsMark{line, depths.at(entry.PublishedAt)})
		line += entryHeight
	}
	for _, sheet := range sheets {
		marks = append(marks, soundingsMark{line, depths.at(sheet.Items[0].PublishedAt)})
		line += sheetHeight + math.Ceil(float64(len(sheet.Items))/rowLen)*rowHeight
	}
	if len(marks) > 0 {
		marks = append(marks, soundingsMark{line, marks[len(marks)-1].depth})
	}
	return &soundingsSurvey{Style: soundingsSurveyStyle(marks, line)}
}

// soundingsMark is how deep it is somewhere down a list.
type soundingsMark struct{ line, depth float64 }

// soundingsSurveyStyle is water that's the right color beside each mark in a list that's
// so many lines long.
func soundingsSurveyStyle(marks []soundingsMark, line float64) template.CSS {
	// The list is between --soundings-dive and --soundings-floor, which are how
	// tall what's above and below it is.
	gradient := func(water []soundingsColor) string {
		var b strings.Builder
		b.WriteString("linear-gradient(" + soundingsColorAt(water, 0) + ", " + soundingsColorAt(water, .03) + " calc(var(--soundings-dive) * .6)")
		for _, m := range marks {
			fmt.Fprintf(&b, ", %s calc(var(--soundings-dive) + (100%% - var(--soundings-dive) - var(--soundings-floor)) * %.3f)",
				soundingsColorAt(water, m.depth), m.line/line)
		}
		b.WriteString(", " + soundingsColorAt(water, 1) + ")")
		return b.String()
	}
	return soundingsStyle(gradient)
}

// newSoundingsLog is newSoundingsSurvey for things in a list without years, newest
// first. A year's link goes to the first thing in it, whose ID is the second thing
// that infoOf returns.
func newSoundingsLog[T any](depths *soundingsDepths, items []T, infoOf func(T) (time.Time, string)) *soundingsSurvey {
	dateOf := func(item T) time.Time {
		date, _ := infoOf(item)
		return date
	}

	groups := groupByYear(items, func(item T) int { return dateOf(item).Year() })
	survey := newSoundingsSurvey(depths, groups, dateOf)

	ids := make(map[string]string, len(groups))
	for _, group := range groups {
		_, ids[fmt.Sprintf("year_%d", group.Year)] = infoOf(group.Items[0])
	}
	for i := range survey.Years {
		survey.Years[i].Anchor = ids[survey.Years[i].Anchor]
	}
	return survey
}

func soundingsStyle(gradient func(water []soundingsColor) string) template.CSS {
	return template.CSS("--day: " + gradient(soundingsWaterDay) + "; --night: " + gradient(soundingsWaterNight))
}
