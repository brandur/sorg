package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSoundingsColorAt(t *testing.T) {
	t.Parallel()

	water := []soundingsColor{{0, 0x000000}, {.5, 0x204060}, {1, 0xffffff}}
	require.Equal(t, "#000000", soundingsColorAt(water, -1))
	require.Equal(t, "#102030", soundingsColorAt(water, .25))
	require.Equal(t, "#204060", soundingsColorAt(water, .5))
	require.Equal(t, "#ffffff", soundingsColorAt(water, 2))
}

// The water has to be the same colors on /soundings, where they're in the
// stylesheet, as it is everywhere else.
func TestSoundingsWater(t *testing.T) {
	t.Parallel()

	css, err := os.ReadFile("content/stylesheets/theme_soundings.css")
	require.NoError(t, err)

	gradients := regexp.MustCompile(`--soundings-water:\s+linear-gradient\((.+)\);`).FindAllStringSubmatch(string(css), -1)
	require.Len(t, gradients, 2)

	for i, water := range [][]soundingsColor{soundingsWaterDay, soundingsWaterNight} {
		colors := make([]string, len(water))
		for j, color := range water {
			colors[j] = fmt.Sprintf("#%06x", color.rgb)
		}
		require.Equal(t, regexp.MustCompile(`#[0-9a-f]{6}`).FindAllString(gradients[i][1], -1), colors)
	}
}

func TestSoundingsDepths(t *testing.T) {
	t.Parallel()

	var (
		day    = func(year int) time.Time { return time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC) }
		depths = newSoundingsDepths([]time.Time{day(2014), day(2026), day(2018)})
	)

	// Newer is never deeper, and dates past either end stay at it.
	last := -1.0
	for year := 2030; year >= 2010; year-- {
		depth := depths.at(day(year))
		require.GreaterOrEqual(t, depth, last)
		last = depth
	}
	require.InDelta(t, depths.at(day(2026)), depths.at(day(2030)), 0)
	require.InDelta(t, depths.at(day(2014)), depths.at(day(2010)), 0)
	require.Less(t, last, 1.0) // the sea floor's under it

	require.Zero(t, newSoundingsDepths(nil).at(day(2020)))

	place := depths.place(day(2018), day(2018).Add(49*time.Hour))
	require.Equal(t, 2, place.Days)
	require.NotEmpty(t, place.Creature)
	require.Zero(t, depths.place(day(2018), day(2017)).Days) // a draft
}

func TestNewSoundingsSurvey(t *testing.T) {
	t.Parallel()

	var (
		dates = []time.Time{
			time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		}
		groups = groupByYear(dates, time.Time.Year)
		survey = newSoundingsSurvey(newSoundingsDepths(dates), groups, func(t time.Time) time.Time { return t })
	)
	require.Equal(t, 2026, survey.NewestYear)
	require.Equal(t, 2024, survey.OldestYear)
	require.Len(t, survey.Years, 3)
	require.Equal(t, "year_2024", survey.Years[1].Anchor) // nothing in 2025
	require.Equal(t, 2, strings.Count(string(survey.Style), "linear-gradient("))

	require.Empty(t, newSoundingsSurvey(newSoundingsDepths(nil), nil, func(t time.Time) time.Time { return t }).Years)
}

func TestNewSoundingsLog(t *testing.T) {
	t.Parallel()

	type item struct {
		date time.Time
		id   string
	}
	var (
		items = []item{
			{time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), "c"},
			{time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), "b"},
			{time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), "a"},
		}
		infoOf = func(i item) (time.Time, string) { return i.date, i.id }
		survey = newSoundingsLog(newSoundingsDepths(nil), items, infoOf)
	)

	// Each year goes to the newest thing in it, and ones without any to an older one.
	anchors := make(map[int]string)
	for _, year := range survey.Years {
		anchors[year.Year] = year.Anchor
	}
	require.Equal(t, map[int]string{2026: "c", 2025: "b", 2024: "b"}, anchors)

	require.Empty(t, newSoundingsLog(newSoundingsDepths(nil), nil, infoOf).Years)
}

// Everyone who might be there has art of their own, rather than falling through to the
// last one's.
func TestSoundingsCreatures(t *testing.T) {
	t.Parallel()

	view, err := os.ReadFile("views/_soundings_creature.tmpl.html")
	require.NoError(t, err)

	for _, creature := range soundingsCreatures {
		for _, name := range creature.names {
			if name != "jellyfish" { // the last, for anyone else
				require.Contains(t, string(view), fmt.Sprintf("if eq . %q", name))
			}
			require.FileExists(t, "content/images/themes/soundings/"+name+".avif")
		}
	}

	// Two in a row never have the same one, and a new piece doesn't change the others'.
	var (
		dates     = make([]time.Time, 40)
		withTurns = func(dates []time.Time) *soundingsDepths {
			return &soundingsDepths{turns: soundingsTurns(dates)}
		}
	)
	for i := range dates {
		dates[i] = time.Date(2026, 6, 1-i*5, 12, 0, 0, 0, time.UTC)
	}
	for _, creature := range soundingsCreatures {
		at := func(depths *soundingsDepths, date time.Time) string {
			depths.dates, depths.depths = []time.Time{date}, []float64{creature.depth}
			return depths.place(date, date).Creature
		}
		for i, date := range dates[1:] {
			require.NotEqual(t, at(withTurns(dates), dates[i]), at(withTurns(dates), date))
			require.Equal(t, at(withTurns(dates[1:]), date), at(withTurns(dates), date))
		}
	}
}

func TestNewSoundingsSheets(t *testing.T) {
	t.Parallel()

	var (
		day     = func(year int) time.Time { return time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC) }
		depths  = newSoundingsDepths([]time.Time{day(2026), day(2022), day(2018)})
		entries = []*SequenceEntry{{PublishedAt: day(2026)}, {PublishedAt: day(2025)}}
		older   = []*SequenceEntry{{PublishedAt: day(2022)}, {PublishedAt: day(2018)}}
		survey  = newSoundingsSheets(depths, entries, groupByYear(older, func(e *SequenceEntry) int { return e.PublishedAt.Year() }))
	)

	// Each sheet's water is the color of its year.
	for _, date := range []time.Time{day(2025), day(2022), day(2018)} {
		require.Contains(t, string(survey.Style), soundingsColorAt(soundingsWaterDay, depths.at(date)))
		require.Contains(t, string(survey.Style), soundingsColorAt(soundingsWaterNight, depths.at(date)))
	}

	require.NotContains(t, string(newSoundingsSheets(depths, nil, nil).Style), "NaN")
}
