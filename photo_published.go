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

	"golang.org/x/xerrors"

	"github.com/brandur/modulir"
)

const (
	// Name of the list of published photo files, which is uploaded to the
	// photographs directory in production by CI after each deploy.
	photoPublishedListName = "_published.txt"

	// How long to wait before trying to load the published list again after
	// failing to, like when offline.
	photoPublishedRetryInterval = 1 * time.Minute
)

// photoStatus is whether a photo's resized files are published to production.
type photoStatus int

const (
	// photoStatusUnknown means that it couldn't be determined whether a photo
	// is published, probably because production can't be reached.
	photoStatusUnknown photoStatus = iota

	// photoStatusPublished means that production has all of a photo's files,
	// so they don't need to be made again, and can be downloaded instead.
	photoStatusPublished

	// photoStatusUnpublished means that production doesn't have a photo, so it
	// needs to be made from its original.
	photoStatusUnpublished
)

// The active published photos list, set up before a build starts.
var photoPublished *publishedPhotos

// publishedPhotos tracks which resized photo files production has, which tells
// a build which photos it needs to make, and which can be downloaded instead.
//
// In CI, it's loaded from a listing of the production bucket made right before
// the build, so it's authoritative. Elsewhere, it's loaded from the list that
// CI publishes after each deploy. That list may be a little out of date, so a
// photo that's not in it is checked against production directly.
type publishedPhotos struct {
	// authoritative is whether files is known to be complete, in which case
	// production isn't checked for photos that aren't in it.
	authoritative bool

	baseURL string
	client  *http.Client
	log     modulir.LoggerInterface

	mu          sync.Mutex
	files       map[string]struct{}
	loaded      bool
	lastAttempt time.Time
}

// initPhotoPublished sets up the published photos list for a build.
func initPhotoPublished() {
	var err error
	photoPublished, err = newPublishedPhotos(getLog(), photoBackfillURL, conf.PhotosPublishedFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading published photos: %v\n", err)
		os.Exit(1)
	}
}

// newPublishedPhotos makes a published photos list. If listPath is set, files
// are loaded from it, and the result is authoritative. Otherwise, they're
// fetched from production when first needed.
func newPublishedPhotos(log modulir.LoggerInterface, baseURL, listPath string) (*publishedPhotos, error) {
	p := &publishedPhotos{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 30 * time.Second},
		files:   make(map[string]struct{}),
		log:     log,
	}

	if listPath != "" {
		f, err := os.Open(listPath)
		if err != nil {
			return nil, xerrors.Errorf("error opening published photos list: %w", err)
		}
		defer f.Close()

		if err := p.read(f); err != nil {
			return nil, err
		}

		p.authoritative = true
		p.loaded = true
		log.Infof("Published photos: loaded %d file(s) from %s", len(p.files), listPath)
	}

	return p, nil
}

// status returns whether production has all of a photo's files, which are
// relative to the photographs directory.
//
// Without a list, as in tests, every photo is unpublished, so it's made from
// its original like it would be without this system.
func (p *publishedPhotos) status(ctx context.Context, files []string) photoStatus {
	if p == nil {
		return photoStatusUnpublished
	}

	if p.has(ctx, files) {
		return photoStatusPublished
	}

	if p.authoritative {
		return photoStatusUnpublished
	}

	// The list may not include a photo published since it was loaded, like one
	// that just came in with `git pull`, so ask production. Checking one file
	// is enough because they're all uploaded together.
	status := p.probe(ctx, files[0])
	if status == photoStatusPublished {
		p.mu.Lock()
		for _, file := range files {
			p.files[file] = struct{}{}
		}
		p.mu.Unlock()
	}
	return status
}

// has returns whether all of files are in the list, loading it first if it
// hasn't been yet.
func (p *publishedPhotos) has(ctx context.Context, files []string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.loaded && time.Since(p.lastAttempt) >= photoPublishedRetryInterval {
		p.lastAttempt = time.Now()
		if err := p.fetch(ctx); err != nil {
			p.log.Errorf("Published photos: will retry in %v: %v", photoPublishedRetryInterval, err)
		} else {
			p.loaded = true
			p.log.Infof("Published photos: loaded %d file(s) from production", len(p.files))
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
func (p *publishedPhotos) fetch(ctx context.Context) error {
	listURL, err := url.JoinPath(p.baseURL, photoPublishedListName)
	if err != nil {
		return xerrors.Errorf("error building URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return xerrors.Errorf("error creating request: %w", err)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return xerrors.Errorf("error fetching '%s': %w", listURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return xerrors.Errorf("unexpected status code fetching '%s': %d", listURL, resp.StatusCode)
	}

	return p.read(resp.Body)
}

// read adds files from a list with one per line. Must be called with mu held
// unless p isn't shared yet.
func (p *publishedPhotos) read(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if file := strings.TrimSpace(scanner.Text()); file != "" {
			p.files[file] = struct{}{}
		}
	}
	if err := scanner.Err(); err != nil {
		return xerrors.Errorf("error reading published photos list: %w", err)
	}
	return nil
}

// probe asks production whether it has a file.
func (p *publishedPhotos) probe(ctx context.Context, file string) photoStatus {
	fileURL, err := url.JoinPath(p.baseURL, filepath.ToSlash(file))
	if err != nil {
		p.log.Errorf("Published photos: error building URL: %v", err)
		return photoStatusUnknown
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fileURL, nil)
	if err != nil {
		p.log.Errorf("Published photos: error creating request: %v", err)
		return photoStatusUnknown
	}

	resp, err := p.client.Do(req)
	if err != nil {
		p.log.Errorf("Published photos: error checking '%s': %v", fileURL, err)
		return photoStatusUnknown
	}
	resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return photoStatusPublished
	case http.StatusNotFound:
		return photoStatusUnpublished
	default:
		p.log.Errorf("Published photos: unexpected status code checking '%s': %d", fileURL, resp.StatusCode)
		return photoStatusUnknown
	}
}
