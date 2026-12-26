package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardPhotoPath(t *testing.T) {
	t.Parallel()

	var (
		sourceDir = t.TempDir()
		imagesDir = filepath.Join(sourceDir, "content", "images", "river")
	)
	require.NoError(t, os.MkdirAll(imagesDir, 0o755))
	for _, name := range []string{"shrine.jpg", "shrine@2x.jpg", "small.png", "diagram.svg"} {
		require.NoError(t, os.WriteFile(filepath.Join(imagesDir, name), nil, 0o600))
	}

	require.Equal(t, filepath.Join(imagesDir, "shrine@2x.jpg"), cardPhotoPath(sourceDir, "/assets/images/river/shrine.jpg"))
	require.Equal(t, filepath.Join(imagesDir, "small.png"), cardPhotoPath(sourceDir, "/assets/images/river/small.png"))

	require.Empty(t, cardPhotoPath(sourceDir, ""))
	require.Empty(t, cardPhotoPath(sourceDir, "/assets/images/river/diagram.svg"))
	require.Empty(t, cardPhotoPath(sourceDir, "/assets/images/river/missing.jpg"))
	require.Empty(t, cardPhotoPath(sourceDir, "/photographs/fragments/romance-of-europe/berlin-graffiti.jpg"))
}
