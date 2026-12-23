package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/modules/builder"
)

func TestFetchVideo(t *testing.T) {
	// Serves originals with their path as content, failing for anything
	// under /broken/. Counts requests.
	type server struct {
		url      string
		requests atomic.Int32
	}
	setup := func(t *testing.T, publishedList string) (*builder.Context, *server) {
		t.Helper()

		s := &server{}
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.requests.Add(1)
			if filepath.Dir(r.URL.Path) == "/broken" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(r.URL.Path)) //nolint:gosec
		}))
		t.Cleanup(ts.Close)
		s.url = ts.URL

		listPath := filepath.Join(t.TempDir(), "published.txt")
		require.NoError(t, os.WriteFile(listPath, []byte(publishedList), 0o600))

		published, err := newPublishedAssets(getLog(), "videos", "https://example.com/videos", listPath)
		require.NoError(t, err)

		prevPublished := videoPublished
		videoPublished = published
		t.Cleanup(func() { videoPublished = prevPublished })

		c := builder.NewContext(&builder.Args{Log: logrus.New(), SourceDir: t.TempDir()})
		return c, s
	}

	targetDir := func(c *builder.Context) string {
		return filepath.Join(c.SourceDir, "content", "videos", "atoms", "abc")
	}

	t.Run("PublishedVideoIsSkipped", func(t *testing.T) {
		c, s := setup(t, "atoms/abc/published.mp4\n")

		executed, err := fetchVideo(t.Context(), c, targetDir(c), s.url+"/published.mp4?dl=1")
		require.NoError(t, err)
		require.False(t, executed)

		require.Equal(t, int32(0), s.requests.Load())
		require.NoFileExists(t, filepath.Join(targetDir(c), "published.mp4"))
	})

	t.Run("UnpublishedVideoIsFetched", func(t *testing.T) {
		c, s := setup(t, "atoms/abc/published.mp4\n")

		executed, err := fetchVideo(t.Context(), c, targetDir(c), s.url+"/new.mp4?dl=1")
		require.NoError(t, err)
		require.True(t, executed)

		data, err := os.ReadFile(filepath.Join(targetDir(c), "new.mp4"))
		require.NoError(t, err)
		require.Equal(t, "/new.mp4", string(data))

		// Done, so not fetched again.
		executed, err = fetchVideo(t.Context(), c, targetDir(c), s.url+"/new.mp4?dl=1")
		require.NoError(t, err)
		require.False(t, executed)
		require.Equal(t, int32(1), s.requests.Load())
	})

	t.Run("FailedFetchLeavesNoFile", func(t *testing.T) {
		c, s := setup(t, "")

		_, err := fetchVideo(t.Context(), c, targetDir(c), s.url+"/broken/video.mp4")
		require.ErrorContains(t, err, "unexpected status code")

		require.NoFileExists(t, filepath.Join(targetDir(c), "video.mp4"))
	})
}
