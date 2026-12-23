package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPublishedAssets(t *testing.T) {
	const list = "001.jpg\n001@2x.jpg\n\nsequences/002.jpg\n"

	// Serves the list, the files in it, and 404s for anything else. Counts
	// requests by method.
	type server struct {
		url        string
		gets       atomic.Int32
		heads      atomic.Int32
		listStatus atomic.Int32
	}
	setup := func(t *testing.T, extra ...string) *server {
		t.Helper()

		s := &server{}
		s.listStatus.Store(http.StatusOK)
		files := map[string]bool{"/photographs/001.jpg": true, "/photographs/001@2x.jpg": true}
		for _, file := range extra {
			files["/photographs/"+file] = true
		}

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				s.heads.Add(1)
			} else {
				s.gets.Add(1)
			}

			switch {
			case r.URL.Path == "/photographs/"+assetPublishedListName:
				w.WriteHeader(int(s.listStatus.Load()))
				_, _ = w.Write([]byte(list))
			case files[r.URL.Path]:
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(ts.Close)

		s.url = ts.URL + "/photographs"
		return s
	}

	t.Run("ListedPhotoIsPublished", func(t *testing.T) {
		s := setup(t)
		p, err := newPublishedAssets(getLog(), "photos", s.url, "")
		require.NoError(t, err)

		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"001.jpg", "001@2x.jpg"}))
		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"sequences/002.jpg"}))

		// The list is fetched once, and production isn't asked about photos.
		require.Equal(t, int32(1), s.gets.Load())
		require.Equal(t, int32(0), s.heads.Load())
	})

	t.Run("UnlistedPhotoIsCheckedInProduction", func(t *testing.T) {
		s := setup(t, "new.jpg", "new@2x.jpg")
		p, err := newPublishedAssets(getLog(), "photos", s.url, "")
		require.NoError(t, err)

		// Published since the list was made, like after a `git pull`.
		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"new.jpg", "new@2x.jpg"}))
		require.Equal(t, int32(1), s.heads.Load())

		// Remembered, so production isn't asked again.
		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"new.jpg", "new@2x.jpg"}))
		require.Equal(t, int32(1), s.heads.Load())

		// Not published anywhere, like a photo that was just added.
		require.Equal(t, assetStatusUnpublished, p.status(t.Context(), []string{"other.jpg"}))
	})

	t.Run("PartlyListedPhotoIsCheckedInProduction", func(t *testing.T) {
		s := setup(t)
		p, err := newPublishedAssets(getLog(), "photos", s.url, "")
		require.NoError(t, err)

		// A new size of a photo that's otherwise published needs making.
		require.Equal(t, assetStatusUnpublished, p.status(t.Context(), []string{"001_large.jpg", "001.jpg"}))
	})

	t.Run("AuthoritativeListIsNotChecked", func(t *testing.T) {
		s := setup(t, "new.jpg")
		listPath := filepath.Join(t.TempDir(), "published.txt")
		require.NoError(t, os.WriteFile(listPath, []byte(list), 0o600))

		p, err := newPublishedAssets(getLog(), "photos", s.url, listPath)
		require.NoError(t, err)

		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"001.jpg", "001@2x.jpg"}))

		// Production has it, but the list says it doesn't, and the list wins.
		require.Equal(t, assetStatusUnpublished, p.status(t.Context(), []string{"new.jpg"}))

		require.Equal(t, int32(0), s.gets.Load())
		require.Equal(t, int32(0), s.heads.Load())
	})

	t.Run("MissingListFileIsAnError", func(t *testing.T) {
		_, err := newPublishedAssets(getLog(), "photos", "http://localhost", filepath.Join(t.TempDir(), "nope.txt"))
		require.Error(t, err)
	})

	t.Run("ListFailureIsRetried", func(t *testing.T) {
		s := setup(t)
		s.listStatus.Store(http.StatusServiceUnavailable)
		p, err := newPublishedAssets(getLog(), "photos", s.url, "")
		require.NoError(t, err)

		// Without the list, production is asked directly.
		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"001.jpg", "001@2x.jpg"}))
		require.Equal(t, int32(1), s.gets.Load())
		require.Equal(t, int32(1), s.heads.Load())

		// Not retried right away, so this one is checked in production too,
		// which doesn't have it.
		require.Equal(t, assetStatusUnpublished, p.status(t.Context(), []string{"sequences/002.jpg"}))
		require.Equal(t, int32(1), s.gets.Load())

		// But is after a while.
		s.listStatus.Store(http.StatusOK)
		p.lastAttempt = time.Now().Add(-assetPublishedRetryInterval)
		require.Equal(t, assetStatusPublished, p.status(t.Context(), []string{"sequences/002.jpg"}))
		require.Equal(t, int32(2), s.gets.Load())
	})

	t.Run("UnreachableIsUnknown", func(t *testing.T) {
		p, err := newPublishedAssets(getLog(), "photos", "http://127.0.0.1:1/photographs", "")
		require.NoError(t, err)

		require.Equal(t, assetStatusUnknown, p.status(t.Context(), []string{"001.jpg"}))
	})

	t.Run("NilIsUnpublished", func(t *testing.T) {
		var p *publishedAssets
		require.Equal(t, assetStatusUnpublished, p.status(t.Context(), []string{"001.jpg"}))
	})
}
