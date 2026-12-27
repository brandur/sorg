package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/brandur/sorg/internal/builder"
)

const (
	// Name of the list of an asset kind's published files, which is uploaded
	// to the kind's directory in production (like `photographs/` or
	// `videos/`) by CI after each deploy.
	assetPublishedListName = "_published.txt"

	// How long to wait before trying to load the published list again after
	// failing to, like when offline.
	assetPublishedRetryInterval = 1 * time.Minute

	// Where the site, and therefore its published assets, lives. Assets are
	// public, so fetching them needs no AWS credentials.
	assetPublishedBaseURL = "https://brandur.org"
)

// assetKind is a kind of static asset that the build makes or downloads from
// an original, but that isn't stored in Git because it's too big, like resized
// photos or videos. Each kind lives in its own directory under `content/`,
// which is served at the same path on the site.
type assetKind struct {
	// dir is the kind's directory under `content/` and on the site, like
	// `photographs`.
	dir string

	// name is the kind's plural name, used in logs, like `photos`.
	name string
}

var (
	assetKindPhotos = assetKind{dir: "photographs", name: "photos"}
	assetKindVideos = assetKind{dir: "videos", name: "videos"}
)

// baseURL is where the kind's files are published in production.
func (k assetKind) baseURL() string {
	return assetPublishedBaseURL + "/" + k.dir
}

// assetStatus is whether an asset's files are published to production.
type assetStatus int

const (
	// assetStatusUnknown means that it couldn't be determined whether an
	// asset is published, probably because production can't be reached.
	assetStatusUnknown assetStatus = iota

	// assetStatusPublished means that production has all of an asset's files,
	// so they don't need to be made again, and can be downloaded instead.
	assetStatusPublished

	// assetStatusUnpublished means that production doesn't have an asset, so
	// it needs to be made from its original.
	assetStatusUnpublished
)

// The active published lists for each asset kind, set up before a build
// starts.
var (
	photoPublished *publishedAssets
	videoPublished *publishedAssets
)

// publishedAssets tracks which files of one asset kind production has, which
// tells a build which assets it needs to make, and which can be downloaded
// instead.
//
// In CI, it's loaded from a listing of the production bucket made right before
// the build, so it's authoritative. Elsewhere, it's loaded from the list that
// CI publishes after each deploy. That list may be a little out of date, so an
// asset that's not in it is checked against production directly.
type publishedAssets struct {
	// authoritative is whether files is known to be complete, in which case
	// production isn't checked for assets that aren't in it.
	authoritative bool

	baseURL string
	client  *http.Client
	log     builder.LoggerInterface
	name    string

	mu          sync.Mutex
	files       map[string]struct{}
	loaded      bool
	lastAttempt time.Time
}

// initAssetsPublished sets up the published lists for a build.
func initAssetsPublished() {
	mustNew := func(kind assetKind, listPath string) *publishedAssets {
		p, err := newPublishedAssets(getLog(), kind.name, kind.baseURL(), listPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading published %s: %v\n", kind.name, err)
			os.Exit(1)
		}
		return p
	}

	photoPublished = mustNew(assetKindPhotos, conf.PhotosPublishedFile)
	videoPublished = mustNew(assetKindVideos, conf.VideosPublishedFile)
}

// newPublishedAssets makes a published list for the asset kind called name
// (used in logs) whose files are at baseURL. If listPath is set, files are
// loaded from it, and the result is authoritative. Otherwise, they're fetched
// from production when first needed.
func newPublishedAssets(log builder.LoggerInterface, name, baseURL, listPath string) (*publishedAssets, error) {
	p := &publishedAssets{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 30 * time.Second},
		files:   make(map[string]struct{}),
		log:     log,
		name:    name,
	}

	if listPath != "" {
		f, err := os.Open(listPath)
		if err != nil {
			return nil, fmt.Errorf("error opening published %s list: %w", name, err)
		}
		defer f.Close()

		if err := p.read(f); err != nil {
			return nil, err
		}

		p.authoritative = true
		p.loaded = true
		log.Infof("Published %s: loaded %d file(s) from %s", name, len(p.files), listPath)
	}

	return p, nil
}

// status returns whether production has all of an asset's files, which are
// relative to the asset kind's directory.
//
// Without a list, as in tests, every asset is unpublished, so it's made from
// its original like it would be without this system.
func (p *publishedAssets) status(ctx context.Context, files []string) assetStatus {
	if p == nil {
		return assetStatusUnpublished
	}

	if p.has(ctx, files) {
		return assetStatusPublished
	}

	if p.authoritative {
		return assetStatusUnpublished
	}

	// The list may not include an asset published since it was loaded, like one
	// that just came in with `git pull`, so ask production. Checking one file
	// is enough because they're all uploaded together.
	status := p.probe(ctx, files[0])
	if status == assetStatusPublished {
		p.mu.Lock()
		for _, file := range files {
			p.files[file] = struct{}{}
		}
		p.mu.Unlock()
	}
	return status
}

// listed returns whether production is sure to have a file, without asking it.
// That's only known when the list is authoritative.
func (p *publishedAssets) listed(file string) bool {
	if p == nil || !p.authoritative {
		return false
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	_, ok := p.files[file]
	return ok
}

// has returns whether all of files are in the list, loading it first if it
// hasn't been yet.
func (p *publishedAssets) has(ctx context.Context, files []string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.loaded && time.Since(p.lastAttempt) >= assetPublishedRetryInterval {
		p.lastAttempt = time.Now()
		if err := p.fetch(ctx); err != nil {
			p.log.Errorf("Published %s: will retry in %v: %v", p.name, assetPublishedRetryInterval, err)
		} else {
			p.loaded = true
			p.log.Infof("Published %s: loaded %d file(s) from production", p.name, len(p.files))
		}
	}

	for _, file := range files {
		if _, ok := p.files[file]; !ok {
			return false
		}
	}
	return true
}

// fetch loads the list from production. Must be called with mu held.
func (p *publishedAssets) fetch(ctx context.Context) error {
	listURL, err := url.JoinPath(p.baseURL, assetPublishedListName)
	if err != nil {
		return fmt.Errorf("error building URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return fmt.Errorf("error creating request: %w", err)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("error fetching '%s': %w", listURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code fetching '%s': %d", listURL, resp.StatusCode)
	}

	return p.read(resp.Body)
}

// read adds files from a list with one per line. Must be called with mu held
// unless p isn't shared yet.
func (p *publishedAssets) read(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if file := strings.TrimSpace(scanner.Text()); file != "" {
			p.files[file] = struct{}{}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading published %s list: %w", p.name, err)
	}
	return nil
}

// probe asks production whether it has a file.
func (p *publishedAssets) probe(ctx context.Context, file string) assetStatus {
	fileURL, err := url.JoinPath(p.baseURL, filepath.ToSlash(file)) //nolint:gosec // file is the site's own asset path
	if err != nil {
		p.log.Errorf("Published %s: error building URL: %v", p.name, err)
		return assetStatusUnknown
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fileURL, nil)
	if err != nil {
		p.log.Errorf("Published %s: error creating request: %v", p.name, err)
		return assetStatusUnknown
	}

	resp, err := p.client.Do(req)
	if err != nil {
		p.log.Errorf("Published %s: error checking '%s': %v", p.name, fileURL, err)
		return assetStatusUnknown
	}
	resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return assetStatusPublished
	case http.StatusNotFound:
		return assetStatusUnpublished
	default:
		p.log.Errorf("Published %s: unexpected status code checking '%s': %d", p.name, fileURL, resp.StatusCode)
		return assetStatusUnknown
	}
}
