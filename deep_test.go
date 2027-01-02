package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const deepSource = "content/deep/_meta.toml"

// Everything that's been drawn for Soundings is in the inventory, and its pictures are
// there and the size that it says.
func TestDeep(t *testing.T) {
	t.Parallel()

	const artDir = "content/images/themes/soundings/"

	inventory, err := readDeep(deepSource)
	require.NoError(t, err)

	listed := make(map[string]struct{})
	for i, s := range inventory.Specimens {
		require.Equal(t, i+1, s.Number)
		listed[s.Art] = struct{}{}

		data, err := os.ReadFile(artDir + s.Art + ".webp")
		require.NoError(t, err, s.Name)
		width, height := webpSize(t, data)
		require.Equal(t, []int{width, height}, []int{s.Width, s.Height}, "width and height of %s", s.Art)

		require.FileExists(t, artDir+s.Art+".avif")
		for _, extension := range []string{".avif", ".webp"} {
			if s.Small {
				require.FileExists(t, artDir+s.Art+"-small"+extension)
			} else {
				require.NoFileExists(t, artDir+s.Art+"-small"+extension, "%s should have small = true", s.Art)
			}
		}

		if s.Large > 0 {
			require.Contains(t, []string{"", "row", "wide"}, s.Shape, "the page only knows how wide these are")
			require.FileExists(t, artDir+s.Art+"-large.avif")
			data, err := os.ReadFile(artDir + s.Art + "-large.webp")
			require.NoError(t, err, s.Name)
			width, _ := webpSize(t, data)
			require.Equal(t, width, s.Large, "large of %s", s.Art)
		} else {
			require.NoFileExists(t, artDir+s.Art+"-large.webp", "%s should have large", s.Art)
		}

		if len(s.Spot) == 0 {
			require.NotEmpty(t, s.Alt, s.Name)
		}
		if s.Shape != "" {
			require.Contains(t, []string{"long", "row", "tall", "wide"}, s.Shape, s.Name)
		}
	}

	// Scenery, paper, and other versions of what's listed.
	scenery := []string{"buoy", "diver", "jellyfish-far", "marble-*", "paper", "reef", "sea", "sea-night", "seabed", "sky", "sky-night", "wall"}

	files, err := filepath.Glob(artDir + "*.webp")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(file), ".webp"), "-small"), "-large")
		isScenery := false
		for _, pattern := range scenery {
			matched, err := filepath.Match(pattern, name)
			require.NoError(t, err)
			isScenery = isScenery || matched
		}
		if !isScenery {
			require.Contains(t, listed, name, "new art has to be in %s, or scenery in this test", deepSource)
		}
	}

	// Anyone who's beside something can be counted.
	for _, creature := range soundingsCreatures {
		for _, name := range creature.names {
			require.Contains(t, listed, name)
		}
	}
}

func TestDeepCount(t *testing.T) {
	t.Parallel()

	var (
		day       = func(day int) time.Time { return time.Date(2026, 6, day, 12, 0, 0, 0, time.UTC) }
		depths    = newSoundingsDepths([]time.Time{day(1), day(9)})
		inventory = &deep{}
	)
	for _, creature := range soundingsCreatures {
		for _, name := range creature.names {
			inventory.Specimens = append(inventory.Specimens, &deepSpecimen{Art: name})
		}
	}

	// Two at the same time have the same one, and the newest is the latest whatever order
	// they're in.
	older, newer := day(3), day(3).Add(time.Hour)
	require.Equal(t, depths.creature(older), depths.creature(newer))
	inventory.count(depths, []*deepSighting{{PublishedAt: newer, Title: "Newer"}, {PublishedAt: older, Title: "Older"}})

	require.Equal(t, 2, inventory.NumSightings)
	for _, s := range inventory.Specimens {
		if s.Art != depths.creature(older) {
			require.Zero(t, s.Sightings)
			require.Nil(t, s.Latest)
			continue
		}
		require.Equal(t, 2, s.Sightings)
		require.Equal(t, "Newer", s.Latest.Title)
	}
}

// webpSize reads how large a WebP with transparency is from its header.
func webpSize(t *testing.T, data []byte) (int, int) {
	t.Helper()

	require.Greater(t, len(data), 30)
	require.Equal(t, "VP8X", string(data[12:16]))
	uint24 := func(b []byte) int { return int(binary.LittleEndian.Uint32([]byte{b[0], b[1], b[2], 0})) }
	return uint24(data[24:27]) + 1, uint24(data[27:30]) + 1
}
