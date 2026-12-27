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
)

func TestAssetBackfiller(t *testing.T) {
	setup := func(t *testing.T, handler http.HandlerFunc) *assetBackfiller {
		t.Helper()

		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)

		dir := t.TempDir()
		return newAssetBackfiller(getLog(), "photos", server.URL+"/photographs",
			filepath.Join(dir, "photographs"), filepath.Join(dir, "staging"))
	}

	write := func(t *testing.T, b *assetBackfiller, file, content string) {
		t.Helper()
		target := filepath.Join(b.dir, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(content), 0o600))
	}

	// Each batch stages files in its own directory, which is removed after.
	requireStagingEmpty := func(t *testing.T, b *assetBackfiller) {
		t.Helper()
		entries, err := os.ReadDir(b.stagingDir)
		require.NoError(t, err)
		require.Empty(t, entries)
	}

	requireContent := func(t *testing.T, b *assetBackfiller, file, content string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(b.dir, file))
		require.NoError(t, err)
		require.Equal(t, content, string(data))
	}

	servePath := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.URL.Path)) //nolint:gosec
	}

	t.Run("FetchesOnlyMissingFiles", func(t *testing.T) {
		b := setup(t, servePath)
		write(t, b, "sequences/001.jpg", "local")

		b.add("sequences/001", []string{"sequences/001.jpg", "sequences/001@2x.jpg"})
		require.NoError(t, b.fetchPending(t.Context()))

		requireContent(t, b, "sequences/001.jpg", "local")
		requireContent(t, b, "sequences/001@2x.jpg", "/photographs/sequences/001@2x.jpg")
		requireStagingEmpty(t, b)
	})

	t.Run("AddsEachPhotoOnce", func(t *testing.T) {
		b := setup(t, servePath)

		b.add("001", []string{"001.jpg", "001@2x.jpg"})
		b.add("001", []string{"001.jpg", "001@2x.jpg"})

		require.Len(t, b.pending, 1)
	})

	t.Run("NotFoundIsNotRetried", func(t *testing.T) {
		b := setup(t, http.NotFound)

		b.add("001", []string{"001.jpg", "001@2x.jpg"})
		require.NoError(t, b.fetchPending(t.Context()))

		require.Empty(t, b.pending)
		require.NoFileExists(t, filepath.Join(b.dir, "001.jpg"))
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

		b.add("001", []string{"001.jpg", "001@2x.jpg"})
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

		b.add("001", []string{"001.jpg", "001@2x.jpg"})
		require.Error(t, b.fetchPending(t.Context()))

		require.NoFileExists(t, filepath.Join(b.dir, "001.jpg"))
		requireStagingEmpty(t, b)
	})

	t.Run("FetchesOptionalFilesThatArePublished", func(t *testing.T) {
		b := setup(t, servePath)
		files := []string{"001.avif", "001@2x.avif", "001_large.avif"}

		// Without a list, it's not known whether production has them.
		b.addOptional("001", files)
		require.NoError(t, b.fetchPending(t.Context()))
		require.NoFileExists(t, filepath.Join(b.dir, "001.avif"))

		b.published = &publishedAssets{
			authoritative: true, loaded: true,
			files: map[string]struct{}{"002.avif": {}, "002@2x.avif": {}},
		}
		write(t, b, "002@2x.avif", "local")

		// The same photo can have both kinds.
		b.add("002", []string{"002.jpg"})
		b.addOptional("002", []string{"002.avif", "002@2x.avif", "002_large.avif"})
		require.NoError(t, b.fetchPending(t.Context()))

		requireContent(t, b, "002.jpg", "/photographs/002.jpg")
		requireContent(t, b, "002.avif", "/photographs/002.avif")
		requireContent(t, b, "002@2x.avif", "local")
		require.NoFileExists(t, filepath.Join(b.dir, "002_large.avif"))
		require.Empty(t, b.pending)
	})

	t.Run("NilIsNoOp", func(_ *testing.T) {
		var b *assetBackfiller
		b.add("001", []string{"001.jpg"})
		b.addOptional("001", []string{"001.avif"})
	})
}

func TestCompareBackfillPhotos(t *testing.T) {
	photos := []*backfillAsset{
		{slug: "sequences/003", optional: true}, {slug: "twitter/999-1"}, {slug: "123"}, {slug: "sequences/001"}, {slug: "atoms/abc/one"}, {slug: "sequences/002"},
	}
	slices.SortFunc(photos, compareBackfillAssets)

	slugs := make([]string, 0, len(photos))
	for _, photo := range photos {
		slugs = append(slugs, photo.slug)
	}
	require.Equal(t, []string{"sequences/002", "sequences/001", "atoms/abc/one", "123", "twitter/999-1", "sequences/003"}, slugs)
}
