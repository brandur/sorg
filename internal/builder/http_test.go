package builder

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildNotifier(t *testing.T) {
	t.Parallel()

	n := newBuildNotifier()
	first := n.WaitSince("")

	select {
	case <-first:
		require.FailNow(t, "notified before a build completed")
	default:
	}

	n.Broadcast()
	<-first

	// A new wait is for the next build.
	select {
	case <-n.WaitSince(""):
		require.FailNow(t, "notified of a build that already completed")
	default:
	}
}

func TestBuildNotifierWaitSince(t *testing.T) {
	t.Parallel()

	isDone := func(c <-chan struct{}) bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	}

	n := newBuildNotifier()
	initial := n.BuildID()

	// A page from before a restart waits for the first build.
	beforeRestart := n.WaitSince("1-5")
	require.False(t, isDone(beforeRestart))
	require.False(t, isDone(n.WaitSince(initial)))

	n.Broadcast()
	require.True(t, isDone(beforeRestart))
	require.True(t, isDone(n.WaitSince("1-5")))
	require.True(t, isDone(n.WaitSince(initial)))
	require.False(t, isDone(n.WaitSince(n.BuildID())))
}

func TestLiveReloadJSHandler(t *testing.T) {
	t.Parallel()

	builds := newBuildNotifier()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/live_reload.js", nil)
	getLiveReloadJSHandler(builds)(recorder, request)

	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
	require.Contains(t, recorder.Body.String(), `encodeURIComponent("`+builds.BuildID()+`")`)
	require.NotContains(t, recorder.Body.String(), "{{")
}

func TestLiveReloadHandler(t *testing.T) {
	t.Parallel()

	newContext := func() *Context {
		return NewContext(&Args{Log: &Logger{Level: LevelInfo}})
	}

	// Opens the event stream and returns a reader positioned after its opening
	// comment, so that the handler is waiting on a build.
	open := func(t *testing.T, ctx context.Context, url string) *bufio.Reader {
		t.Helper()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { resp.Body.Close() })

		require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))

		reader := bufio.NewReader(resp.Body)
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, ": connected\n", line)
		return reader
	}

	t.Run("SendsBuildComplete", func(t *testing.T) {
		t.Parallel()

		builds := newBuildNotifier()
		server := httptest.NewServer(getLiveReloadHandler(newContext(), builds, nil))
		defer server.Close()

		reader := open(t, context.Background(), server.URL)
		builds.Broadcast()

		var event strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			event.WriteString(line)
		}
		require.Equal(t, "\nevent: build_complete\ndata: {}\n\n", event.String())
	})

	t.Run("SendsBuildCompleteForEarlierBuild", func(t *testing.T) {
		t.Parallel()

		builds := newBuildNotifier()
		buildID := builds.BuildID()
		builds.Broadcast()

		server := httptest.NewServer(getLiveReloadHandler(newContext(), builds, nil))
		defer server.Close()

		// The build completed before the stream opened.
		event, err := io.ReadAll(open(t, context.Background(), server.URL+"?build="+buildID))
		require.NoError(t, err)
		require.Equal(t, "\nevent: build_complete\ndata: {}\n\n", string(event))
	})

	t.Run("EndsOnShutdown", func(t *testing.T) {
		t.Parallel()

		shutdown := make(chan struct{})
		server := httptest.NewServer(getLiveReloadHandler(newContext(), newBuildNotifier(), shutdown))
		defer server.Close()

		reader := open(t, context.Background(), server.URL)
		close(shutdown)

		// The stream ends without an event.
		rest, err := reader.ReadString(0)
		require.Error(t, err)
		require.Equal(t, "\n", rest)
	})

	t.Run("EndsOnDisconnect", func(t *testing.T) {
		t.Parallel()

		done := make(chan struct{})
		handler := getLiveReloadHandler(newContext(), newBuildNotifier(), nil)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(done)
			handler(w, r)
		}))
		defer server.Close()

		ctx, cancel := context.WithCancel(context.Background())
		open(t, ctx, server.URL)
		cancel()

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "handler didn't end after the client disconnected")
		}
	})
}

func TestGetTargetDirHandler(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.css"), []byte("a {}"), 0o600))

	recorder := httptest.NewRecorder()
	getTargetDirHandler(dir)(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/a.css", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "a {}", recorder.Body.String())
	require.Equal(t, "no-cache", recorder.Header().Get("Cache-Control"))
}
