package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/builder"
)

// Picking Astrid's outfits, and the charms that unlock some of them, is spread
// over scripts in a few views and theme_dead.css, and what's remembered from one
// page to the next. So this tests it on real pages in headless Chrome. The tests
// themselves are in testdata/dead_outfits.html.
//
// Skipped with -short, and where there's no Chrome, except in CI.
func TestDeadOutfitsInBrowser(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping browser test with -short")
	}

	chrome := findChrome()
	if chrome == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("Chrome not found; set CHROME_BIN")
		}
		t.Skip("Chrome not found; set CHROME_BIN to run this test")
	}

	type result struct {
		Name  string `json:"name"`
		Error string `json:"error"`
	}

	var (
		dir     = t.TempDir()
		mux     = http.NewServeMux()
		results = make(chan []result, 1)
	)

	c := builder.NewContext(&builder.Args{
		Concurrency: 1,
		Log:         getLog(),
		SourceDir:   ".",
		TargetDir:   dir,
	})
	for _, page := range []string{"astrid", "human", "john-muir-trail", "newsletter", "search", "uses"} {
		_, err := renderPage(t.Context(), c, "./pages/"+page+".tmpl.html", map[string]*Page{}, &sync.RWMutex{})
		require.NoError(t, err)
	}
	_, err := renderStats(t.Context(), c, nil, nil, nil, nil, true)
	require.NoError(t, err)
	for _, section := range []string{"articles", "atoms", "fragments", "sequences"} {
		require.NoError(t, os.MkdirAll(dir+"/"+section, 0o755))
	}
	depths := func() (*soundingsDepths, error) { return newSoundingsDepths(nil), nil }
	_, err = renderArticlesIndex(t.Context(), c, depths, nil, true)
	require.NoError(t, err)
	_, err = renderAtomIndex(t.Context(), c, depths, nil, true)
	require.NoError(t, err)
	_, err = renderFragmentsIndex(t.Context(), c, depths, nil, true)
	require.NoError(t, err)
	_, err = renderSequencesIndex(t.Context(), c, depths, nil, true)
	require.NoError(t, err)
	_, err = renderHome(t.Context(), c, nil, nil, nil, nil, nil, true, true, true, true, true, true)
	require.NoError(t, err)
	_, err = renderNow(t.Context(), c, depths, map[string]*Page{}, &sync.RWMutex{})
	require.NoError(t, err)

	for page, file := range map[string]string{
		"articles":        "articles/index.html",
		"astrid":          "astrid",
		"atoms":           "atoms/index.html",
		"dead":            "dead",
		"fragments":       "fragments/index.html",
		"human":           "human",
		"john-muir-trail": "john-muir-trail",
		"newsletter":      "newsletter",
		"now":             "now/index.html",
		"search":          "search",
		"sequences":       "sequences/index.html",
		"stats":           "stats",
		"uses":            "uses",
	} {
		mux.HandleFunc("GET /"+page, func(w http.ResponseWriter, _ *http.Request) {
			data, err := os.ReadFile(dir + "/" + file)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
		})
	}

	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("content"))))
	mux.Handle("GET /assets/"+Release+"/", http.StripPrefix("/assets/"+Release+"/", http.FileServer(http.Dir("content"))))
	mux.HandleFunc("GET /test", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "testdata/dead_outfits.html")
	})
	mux.HandleFunc("POST /results", func(w http.ResponseWriter, r *http.Request) {
		var res []result
		if err := json.NewDecoder(r.Body).Decode(&res); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		results <- res
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	// Not t.TempDir, which fails the test if Chrome's still writing to it.
	profile, err := os.MkdirTemp("", "sorg-chrome-") //nolint:usetesting
	require.NoError(t, err)
	defer os.RemoveAll(profile)

	cmd := exec.CommandContext(t.Context(), chrome,
		"--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
		"--remote-debugging-port=0", // or else it exits once the page has loaded
		"--user-data-dir="+profile,
		server.URL+"/test")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	require.NoError(t, cmd.Start())
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	select {
	case res := <-results:
		require.NotEmpty(t, res)
		for _, r := range res {
			t.Run(r.Name, func(t *testing.T) { require.Empty(t, r.Error) })
		}
	case <-time.After(60 * time.Second):
		t.Fatal("timed out waiting for the browser")
	}
}

func findChrome() string {
	for _, name := range []string{
		os.Getenv("CHROME_BIN"),
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}
