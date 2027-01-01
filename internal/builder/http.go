package builder

import (
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Public
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Starts serving the built site over HTTP on the configured port. A server
// instance is returned so that it can be shut down gracefully.
func startServingTargetDirHTTP(c *Context, builds *buildNotifier) *http.Server {
	c.Log.Infof("Serving '%s' to: http://localhost:%v/", path.Clean(c.TargetDir), c.Port)

	mux := http.NewServeMux()
	mux.Handle("/", getTargetDirHandler(c.TargetDir))

	server := &http.Server{
		Addr:              fmt.Sprintf(":%v", c.Port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second, // protect against Slowloris attack
	}

	if c.LiveReload {
		// Event streams stay open until a build completes, so they're told to
		// end when the server shuts down, which would otherwise wait on them.
		shutdown := make(chan struct{})
		server.RegisterOnShutdown(func() { close(shutdown) })

		mux.HandleFunc("/live_reload.js", getLiveReloadJSHandler(builds))
		mux.HandleFunc("/live_reload", getLiveReloadHandler(c, builds, shutdown))
	}

	go func() {
		err := server.ListenAndServe()

		// ListenAndServe always returns a non-nil error (but if started
		// successfully, it'll block for a long time).
		if !errors.Is(err, http.ErrServerClosed) {
			exitWithError(fmt.Errorf("error starting HTTP server: %w", err))
		}
	}()

	return server
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private
//
//
//
//////////////////////////////////////////////////////////////////////////////

// buildNotifier tells any number of waiters when a build completes.
type buildNotifier struct {
	mu        sync.Mutex
	next      chan struct{}
	numBuilds int
	startedAt int64
}

func newBuildNotifier() *buildNotifier {
	return &buildNotifier{next: make(chan struct{}), startedAt: time.Now().UnixNano()}
}

// Broadcast notifies everything waiting that a build has completed.
func (n *buildNotifier) Broadcast() {
	n.mu.Lock()
	defer n.mu.Unlock()
	close(n.next)
	n.next = make(chan struct{})
	n.numBuilds++
}

// BuildID identifies the latest completed build. It's different after a
// restart, even for the same number of builds.
func (n *buildNotifier) BuildID() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.buildID()
}

// WaitSince returns a channel that's closed when a build newer than the given
// one completes, which is already closed if one has. With an empty build ID,
// it's closed when the next build completes.
func (n *buildNotifier) WaitSince(buildID string) <-chan struct{} {
	n.mu.Lock()
	defer n.mu.Unlock()

	// Before the first build since a restart there's nothing newer to see yet.
	if buildID != "" && buildID != n.buildID() && n.numBuilds > 0 {
		done := make(chan struct{})
		close(done)
		return done
	}

	return n.next
}

// Must be called with the lock held.
func (n *buildNotifier) buildID() string {
	return fmt.Sprintf("%d-%d", n.startedAt, n.numBuilds)
}

// The JavaScript that pages load to reload themselves after a build.
//
//go:embed live_reload.js
var liveReloadJS string

// getTargetDirHandler serves the built site. Browsers have to check that what
// they've cached is current before using it, because files change while keeping
// their URLs. Without being told to, they guess at how long a file is good for.
func getTargetDirHandler(targetDir string) http.HandlerFunc {
	files := http.FileServer(http.Dir(targetDir))
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}
}

// getLiveReloadHandler serves a stream of server-sent events that sends a
// `build_complete` event when a build completes that's newer than the one in the
// `build` parameter, then ends. The page reloads on the event, which opens a new
// stream.
func getLiveReloadHandler(c *Context, builds *buildNotifier, shutdown <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Subscribe before responding so that a build completing in between
		// isn't missed.
		buildComplete := builds.WaitSince(r.URL.Query().Get("build"))

		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/event-stream")

		logPrefix := c.colorizer.Bold(fmt.Sprintf("<LiveReload %v> ", r.RemoteAddr))
		controller := http.NewResponseController(w)

		// A comment, so the browser sees the stream open right away.
		if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
			return
		}
		if err := controller.Flush(); err != nil {
			c.Log.Errorf(logPrefix+"Error flushing: %v", err)
			return
		}
		c.Log.Infof(logPrefix + "Opened")

		select {
		case <-buildComplete:
			if _, err := fmt.Fprint(w, "event: build_complete\ndata: {}\n\n"); err != nil {
				c.Log.Errorf(logPrefix+"Error writing: %v", err)
				return
			}
			if err := controller.Flush(); err != nil {
				c.Log.Errorf(logPrefix+"Error flushing: %v", err)
				return
			}
			c.Log.Debugf(logPrefix + "Sent build_complete")

		case <-r.Context().Done():
			c.Log.Debugf(logPrefix + "Closed")

		case <-shutdown:
		}
	}
}

// getLiveReloadJSHandler serves the script with the latest build's ID in it, so
// that a page knows which build it was loaded from.
func getLiveReloadJSHandler(builds *buildNotifier) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = fmt.Fprint(w, strings.Replace(liveReloadJS, "{{BUILD_ID}}", builds.BuildID(), 1))
	}
}
