package main

import (
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewSoundings(t *testing.T) {
	t.Parallel()

	day := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 18, 0, 0, 0, time.UTC)
	}

	// Ten fragments, a day apart, and older articles with a long silence.
	writings := make([]recentWriting, 0, 20)
	for i := range 10 {
		writings = append(writings, recentWriting{Kind: "fragment", PublishedAt: day(2026, 12, 30-i), URL: "/fragments/" + string(rune('a'+i))})
	}
	articleDates := []time.Time{
		day(2026, 5, 1), day(2024, 5, 1), day(2024, 4, 1), day(2021, 4, 1), day(2021, 3, 1),
		day(2021, 2, 1), day(2020, 6, 1), day(2020, 5, 1), day(2020, 4, 1), day(2020, 3, 1),
	}
	for i, date := range articleDates {
		writings = append(writings, recentWriting{Kind: "article", PublishedAt: date, URL: "/" + string(rune('a'+i))})
	}
	sequences := []*SequenceEntry{{PublishedAt: day(2026, 12, 29).Add(time.Hour), Slug: "113", Title: "Sogod"}}

	s := newSoundings(writings, sequences)

	require.Equal(t, 2026, s.NewestYear)
	require.Equal(t, 2020, s.OldestYear)

	// Years that nothing was written in go to the next older piece.
	anchors := map[int]string{}
	for _, year := range s.Years {
		anchors[year.Year] = year.Anchor
	}
	require.Equal(t, map[int]string{
		2026: "y2026", 2025: "y2024", 2024: "y2024", 2023: "y2021", 2022: "y2021", 2021: "y2021", 2020: "y2020",
	}, anchors)

	var (
		entries []*soundingsEntry
		scenes  = make([]string, 0, len(s.Stretches))
		seen    = map[string]struct{}{}
	)
	for _, stretch := range s.Stretches {
		entries = append(entries, stretch.Entries...)
		scenes = append(scenes, stretch.Scene)
	}
	require.Equal(t, []string{"reef", "wall", "whales", "squid", "drifters", "jellyfish"}, scenes)
	require.Len(t, entries, soundingsNumRecent+len(articleDates))
	require.Equal(t, "/sequences/113", entries[1].URL)
	for i, entry := range entries {
		require.NotContains(t, seen, entry.URL)
		seen[entry.URL] = struct{}{}
		if i > 0 {
			require.False(t, entry.PublishedAt.After(entries[i-1].PublishedAt))
		}
		if i >= soundingsNumRecent {
			require.Equal(t, "article", entry.Kind)
		}
		require.LessOrEqual(t, entry.Gap, soundingsGapMax)
	}

	// The whales' stretch ends where the longest silence starts.
	require.Equal(t, day(2024, 4, 1), s.Stretches[2].Entries[len(s.Stretches[2].Entries)-1].PublishedAt)
}

func TestNewSoundings_Empty(t *testing.T) {
	t.Parallel()

	s := newSoundings(nil, nil)
	require.Empty(t, s.Years)
	require.Zero(t, s.NewestYear)
}

func TestSoundingsSequenceHook(t *testing.T) {
	t.Parallel()

	hook := func(description string) string {
		return string(soundingsSequenceHook(&SequenceEntry{DescriptionHTML: template.HTML(description)}))
	}

	// Only the first paragraph, and without its markup.
	require.Equal(t, "Rain &amp; seagrapes.", hook("<p><em>Rain</em> &amp; seagrapes.</p>\n<p>More.</p>"))

	// A long one ends with a sentence if it can, and a word if not.
	long := strings.Repeat("and so on ", 30)
	require.Equal(t, strings.Repeat("a", 70)+".", hook("<p>"+strings.Repeat("a", 70)+". Then "+long+"</p>"))
	require.Regexp(t, `^Short\. Then .+…$`, hook("<p>Short. Then "+long+"</p>"))
}
