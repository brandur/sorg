package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/builder"
)

// The newest entries are at full size, and the rest are on contact sheets. Each
// has its ID once, so that links to it on the page work.
func TestRenderSequencesIndex(t *testing.T) {
	var (
		dir     = t.TempDir()
		entries = make([]*SequenceEntry, 0, sequencesIndexLarge+3)
		newest  = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	)

	for i := range cap(entries) {
		slug := fmt.Sprintf("%03d", cap(entries)-i)
		entries = append(entries, &SequenceEntry{
			Photos:      []*Photo{{Slug: slug, OriginalImageURL: "https://example.com/" + slug + ".jpg"}},
			PublishedAt: newest.AddDate(0, -i, 0),
			Slug:        slug,
			Title:       "Entry " + slug,
		})
	}

	c := builder.NewContext(&builder.Args{Concurrency: 1, Log: getLog(), SourceDir: ".", TargetDir: dir})
	require.NoError(t, os.MkdirAll(dir+"/sequences", 0o755))
	_, err := renderSequencesIndex(t.Context(), c, func() (*soundingsDepths, error) { return newSoundingsDepths(nil), nil }, entries, true)
	require.NoError(t, err)

	data, err := os.ReadFile(dir + "/sequences/index.html")
	require.NoError(t, err)

	large, sheets, found := strings.Cut(string(data), `<div id="contact-sheets"`)
	require.True(t, found)

	for i, entry := range entries {
		id := `id="` + entry.Slug + `"`
		require.Equal(t, 1, strings.Count(string(data), id), entry.Slug)
		if i < sequencesIndexLarge {
			require.Contains(t, large, id)
		} else {
			require.Contains(t, sheets, `<li `+id)
		}
	}
	require.Contains(t, sheets, "Enlarge 2025")
	require.NotContains(t, sheets, "Enlarge 2026")
}
