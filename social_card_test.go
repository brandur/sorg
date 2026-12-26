package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/socialcard"
)

func TestCardPhoto(t *testing.T) {
	t.Parallel()

	var (
		sourceDir = t.TempDir()
		imagesDir = filepath.Join(sourceDir, "content", "images", "river")
	)
	require.NoError(t, os.MkdirAll(imagesDir, 0o755))
	for _, name := range []string{"shrine.jpg", "shrine@2x.jpg", "small.png", "diagram.svg"} {
		require.NoError(t, os.WriteFile(filepath.Join(imagesDir, name), nil, 0o600))
	}

	// In the repository.
	retina := &socialcard.Photo{Path: filepath.Join(imagesDir, "shrine@2x.jpg")}
	require.Equal(t, retina, cardPhoto(sourceDir, "/assets/images/river/shrine.jpg"))
	require.Equal(t, retina, cardPhoto(sourceDir, "/assets/images/river/shrine@2x.jpg"))
	require.Equal(t, &socialcard.Photo{Path: filepath.Join(imagesDir, "small.png")},
		cardPhoto(sourceDir, "/assets/images/river/small.png"))

	// Downloaded, so it doesn't matter that it's not there.
	downloaded := &socialcard.Photo{Name: "nanoglyphs/006-moma-rain/moma@2x.jpg"}
	require.Equal(t, downloaded, cardPhoto(sourceDir, "/photographs/nanoglyphs/006-moma-rain/moma.jpg"))
	require.Equal(t, downloaded, cardPhoto(sourceDir, "/photographs/nanoglyphs/006-moma-rain/moma@2x.jpg"))

	require.Nil(t, cardPhoto(sourceDir, ""))
	require.Nil(t, cardPhoto(sourceDir, "/assets/images/river/diagram.svg"))
	require.Nil(t, cardPhoto(sourceDir, "/assets/images/river/missing.jpg"))
}

func TestFetchCardPhoto(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/photographs/issue/published@2x.jpg" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("published"))
	}))
	t.Cleanup(server.Close)

	var (
		baseURL   = server.URL + "/photographs"
		sourceDir = t.TempDir()
		localPath = filepath.Join(sourceDir, "content", "photographs", "issue", "local@2x.jpg")
	)
	require.NoError(t, os.MkdirAll(filepath.Dir(localPath), 0o755))
	require.NoError(t, os.WriteFile(localPath, []byte("local"), 0o600))

	// A local file is used in place, and left there.
	photo := &socialcard.Photo{Name: "issue/local@2x.jpg"}
	cleanup, err := fetchCardPhoto(t.Context(), sourceDir, baseURL, photo)
	require.NoError(t, err)
	require.Equal(t, localPath, photo.Path)
	cleanup()
	require.FileExists(t, localPath)

	// Otherwise it's a copy of the published one, which is removed.
	photo = &socialcard.Photo{Name: "issue/published@2x.jpg"}
	cleanup, err = fetchCardPhoto(t.Context(), sourceDir, baseURL, photo)
	require.NoError(t, err)
	data, err := os.ReadFile(photo.Path)
	require.NoError(t, err)
	require.Equal(t, "published", string(data))
	cleanup()
	require.NoFileExists(t, photo.Path)

	_, err = fetchCardPhoto(t.Context(), sourceDir, baseURL, &socialcard.Photo{Name: "issue/missing@2x.jpg"})
	require.ErrorContains(t, err, "can't be downloaded")
}
