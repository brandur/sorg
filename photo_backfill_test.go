package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/modulir/modules/mimage"
)

var testBackfillSizes = []mimage.PhotoSize{{Suffix: ""}, {Suffix: "@2x"}}

func TestPhotoBackfiller(t *testing.T) {
	setup := func(t *testing.T, handler http.HandlerFunc) *photoBackfiller {
		t.Helper()

		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)

		dir := t.TempDir()
		return newPhotoBackfiller(getLog(), server.URL+"/photographs",
			filepath.Join(dir, "photographs"), filepath.Join(dir, "staging"))
	}

	write := func(t *testing.T, b *photoBackfiller, file, content string) {
		t.Helper()
		target := filepath.Join(b.photosDir, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(content), 0o600))
	}

	requireContent := func(t *testing.T, b *photoBackfiller, file, content string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(b.photosDir, file))
		require.NoError(t, err)
		require.Equal(t, content, string(data))
	}

	servePath := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.URL.Path)) //nolint:gosec
	}

	t.Run("FetchesOnlyMissingFiles", func(t *testing.T) {
		b := setup(t, servePath)
		write(t, b, "sequences/001.marker", "")
		write(t, b, "sequences/001.jpg", "local")

		b.add(filepath.Join(b.photosDir, "sequences"), "001", ".jpg", testBackfillSizes)
		require.NoError(t, b.fetchPending(t.Context()))

		requireContent(t, b, "sequences/001.jpg", "local")
		requireContent(t, b, "sequences/001@2x.jpg", "/photographs/sequences/001@2x.jpg")
	})

	t.Run("SkipsPhotosWithoutMarker", func(t *testing.T) {
		b := setup(t, servePath)

		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)
		require.NoError(t, b.fetchPending(t.Context()))

		require.NoFileExists(t, filepath.Join(b.photosDir, "001.jpg"))
	})

	t.Run("AddsEachPhotoOnce", func(t *testing.T) {
		b := setup(t, servePath)

		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)
		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)

		require.Len(t, b.pending, 1)
	})

	t.Run("NotFoundIsNotRetried", func(t *testing.T) {
		b := setup(t, http.NotFound)
		write(t, b, "001.marker", "")

		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)
		require.NoError(t, b.fetchPending(t.Context()))

		require.Empty(t, b.pending)
		require.NoFileExists(t, filepath.Join(b.photosDir, "001.jpg"))
	})

	t.Run("FailureLeavesPhotosPending", func(t *testing.T) {
		var healthy atomic.Bool
		b := setup(t, func(w http.ResponseWriter, r *http.Request) {
			if !healthy.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			servePath(w, r)
		})
		write(t, b, "001.marker", "")

		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)
		require.Error(t, b.fetchPending(t.Context()))
		require.Len(t, b.pending, 1)

		healthy.Store(true)
		require.NoError(t, b.fetchPending(t.Context()))
		requireContent(t, b, "001.jpg", "/photographs/001.jpg")
	})

	t.Run("TruncatedDownloadIsNotInstalled", func(t *testing.T) {
		b := setup(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("partial"))
		})
		write(t, b, "001.marker", "")

		b.add(b.photosDir, "001", ".jpg", testBackfillSizes)
		require.Error(t, b.fetchPending(t.Context()))

		require.NoFileExists(t, filepath.Join(b.photosDir, "001.jpg"))
	})

	t.Run("NilIsNoOp", func(_ *testing.T) {
		var b *photoBackfiller
		b.add("dir", "001", ".jpg", testBackfillSizes)
	})
}

func TestCompareBackfillPhotos(t *testing.T) {
	photos := []*backfillPhoto{
		{slug: "twitter/999-1"}, {slug: "123"}, {slug: "sequences/001"}, {slug: "atoms/abc/one"}, {slug: "sequences/002"},
	}
	slices.SortFunc(photos, compareBackfillPhotos)

	slugs := make([]string, 0, len(photos))
	for _, photo := range photos {
		slugs = append(slugs, photo.slug)
	}
	require.Equal(t, []string{"sequences/002", "sequences/001", "atoms/abc/one", "123", "twitter/999-1"}, slugs)
}
