package main

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/xerrors"

	"github.com/brandur/modulir"
	"github.com/brandur/modulir/modules/mfile"
	"github.com/brandur/modulir/modules/mimage"
	"github.com/brandur/sorg/modules/scommon"
)

const (
	// Number of photos whose files are moved into place together. See
	// photoBackfiller.fetchBatch.
	photoBackfillBatchSize = 100

	// Number of files to download at once. Kept modest so that a backfill
	// doesn't saturate a connection that's also being used for other things.
	photoBackfillConcurrency = 8

	// How long to wait for more photos to be added before starting work.
	photoBackfillQuiesceTime = 1 * time.Second

	// Bounds for exponential backoff after a failure like being offline.
	photoBackfillRetryInitial = 1 * time.Minute
	photoBackfillRetryLimit   = 30 * time.Minute

	// Where resized photos are published. They're public, so fetching them
	// needs no AWS credentials, and no ImageMagick because they've already been
	// resized.
	photoBackfillURL = "https://brandur.org/photographs"
)

// errPhotoNotPublished is returned when a photo has a marker, but production
// doesn't have a file for it.
var errPhotoNotPublished = errors.New("photo not found in production")

// The active backfiller, or nil when backfilling isn't enabled, which is the
// case for everything except `sorg loop`.
var photoBackfill *photoBackfiller

// photoBackfiller downloads resized photos that are missing locally from
// production.
//
// A photo's marker says that production has its resized files, and lets a build
// skip it. That's all CI needs, but it leaves a fresh checkout with markers for
// photos that it doesn't have. A backfiller fills those in from the background
// so that the build never waits on it.
type photoBackfiller struct {
	baseURL    string
	client     *http.Client
	log        modulir.LoggerInterface
	photosDir  string
	stagingDir string

	// Signals that something's been added to pending.
	wake chan struct{}

	mu      sync.Mutex
	known   map[string]struct{}
	pending []*backfillPhoto
}

// backfillPhoto is a photo which may need its files downloaded.
type backfillPhoto struct {
	// slug is the photo's path relative to the photographs directory, without
	// an extension. e.g. `sequences/112`.
	slug string

	// files are the paths of each of the photo's sizes relative to the
	// photographs directory. e.g. `sequences/112_large@2x.jpg`.
	files []string
}

func newPhotoBackfiller(log modulir.LoggerInterface, baseURL, photosDir, stagingDir string) *photoBackfiller {
	return &photoBackfiller{
		baseURL:    baseURL,
		client:     &http.Client{Timeout: 2 * time.Minute},
		known:      make(map[string]struct{}),
		log:        log,
		photosDir:  photosDir,
		stagingDir: stagingDir,
		wake:       make(chan struct{}, 1),
	}
}

// startPhotoBackfill starts backfilling photos discovered by the build loop.
func startPhotoBackfill() {
	photoBackfill = newPhotoBackfiller(getLog(), photoBackfillURL,
		"./content/photographs", filepath.Join(scommon.TempDir, "photo-backfill"))
	go photoBackfill.run(context.Background())
}

// add tells the backfiller about a photo. It's called for every photo on every
// build loop, so it does as little as possible and leaves looking at the
// filesystem to the background. Safe to call on a nil backfiller.
func (b *photoBackfiller) add(targetDir, targetSlug, targetExt string, sizes []mimage.PhotoSize) {
	if b == nil {
		return
	}

	slug, err := filepath.Rel(b.photosDir, filepath.Join(targetDir, targetSlug))
	if err != nil {
		b.log.Errorf("Photo backfill: %v", err)
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.known[slug]; ok {
		return
	}
	b.known[slug] = struct{}{}

	photo := &backfillPhoto{slug: slug}
	for _, size := range sizes {
		photo.files = append(photo.files, slug+size.Suffix+targetExt)
	}
	b.pending = append(b.pending, photo)

	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// run backfills photos as they're added until the context is cancelled.
func (b *photoBackfiller) run(ctx context.Context) {
	retryDelay := photoBackfillRetryInitial

	for {
		select {
		case <-ctx.Done():
			return
		case <-b.wake:
		}

		// Let the build finish adding photos so they can be ordered together.
		if !sleep(ctx, photoBackfillQuiesceTime) {
			return
		}

		for {
			err := b.fetchPending(ctx)
			if err == nil {
				retryDelay = photoBackfillRetryInitial
				break
			}

			b.log.Errorf("Photo backfill: will retry in %v: %v", retryDelay, err)
			if !sleep(ctx, retryDelay) {
				return
			}
			retryDelay = min(retryDelay*2, photoBackfillRetryLimit)
		}
	}
}

// fetchPending downloads files for all pending photos that need them. If it
// fails, photos that weren't finished are left pending.
func (b *photoBackfiller) fetchPending(ctx context.Context) error {
	b.mu.Lock()
	photos := b.pending
	b.pending = nil
	b.mu.Unlock()

	photos = b.missing(photos)
	if len(photos) < 1 {
		return nil
	}

	slices.SortFunc(photos, compareBackfillPhotos)

	b.log.Infof("Photo backfill: fetching %d photo(s) from production in the background", len(photos))

	var numDone int
	for batch := range slices.Chunk(photos, photoBackfillBatchSize) {
		if err := b.fetchBatch(ctx, batch); err != nil {
			b.mu.Lock()
			b.pending = append(b.pending, photos[numDone:]...)
			b.mu.Unlock()
			return err
		}

		numDone += len(batch)
		b.log.Infof("Photo backfill: %d/%d photo(s) done", numDone, len(photos))
	}

	return nil
}

// missing reduces photos to those with a marker, but which don't have all their
// files. Those without a marker aren't in production yet, and are handled by
// the build, which makes them from their originals.
func (b *photoBackfiller) missing(photos []*backfillPhoto) []*backfillPhoto {
	var missing []*backfillPhoto
	for _, photo := range photos {
		if !mfile.Exists(filepath.Join(b.photosDir, photo.slug+".marker")) {
			continue
		}

		files := slices.DeleteFunc(slices.Clone(photo.files), func(file string) bool {
			return mfile.Exists(filepath.Join(b.photosDir, file))
		})
		if len(files) > 0 {
			missing = append(missing, &backfillPhoto{slug: photo.slug, files: files})
		}
	}
	return missing
}

// fetchBatch downloads files for a set of photos to a staging directory, then
// moves them all into place.
//
// Staging means that an interrupted download never leaves a partial file that
// looks like a finished one. Moving files as a group is because the build loop
// watches the top level photographs directory (for `_meta.toml`), and would
// otherwise rebuild for each one.
func (b *photoBackfiller) fetchBatch(ctx context.Context, photos []*backfillPhoto) error {
	var (
		errs   []error
		mu     sync.Mutex
		sem    = make(chan struct{}, photoBackfillConcurrency)
		staged []string
		wg     sync.WaitGroup
	)

	for _, photo := range photos {
		for _, file := range photo.files {
			sem <- struct{}{}
			wg.Go(func() {
				defer func() { <-sem }()

				err := b.fetchFile(ctx, file)

				mu.Lock()
				defer mu.Unlock()

				switch {
				case errors.Is(err, errPhotoNotPublished):
					// Retrying won't help, so report it and move on.
					b.log.Errorf("Photo backfill: %s has a marker, but production doesn't have %s",
						photo.slug, file)
				case err != nil:
					errs = append(errs, err)
				default:
					staged = append(staged, file)
				}
			})
		}
	}
	wg.Wait()

	// Keep what succeeded even if something else didn't.
	for _, file := range staged {
		target := filepath.Join(b.photosDir, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return xerrors.Errorf("error creating photo directory: %w", err)
		}
		if err := os.Rename(filepath.Join(b.stagingDir, file), target); err != nil {
			return xerrors.Errorf("error moving photo into place: %w", err)
		}
	}

	if len(errs) > 0 {
		// They're likely all the same problem, so one is enough.
		return xerrors.Errorf("%d file(s) failed, including: %w", len(errs), errs[0])
	}
	return nil
}

// fetchFile downloads a single file to the staging directory.
func (b *photoBackfiller) fetchFile(ctx context.Context, file string) error {
	fileURL, err := url.JoinPath(b.baseURL, filepath.ToSlash(file))
	if err != nil {
		return xerrors.Errorf("error building photo URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return xerrors.Errorf("error creating request: %w", err)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return xerrors.Errorf("error fetching photo: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return errPhotoNotPublished
	default:
		return xerrors.Errorf("unexpected status code fetching '%s': %d", fileURL, resp.StatusCode)
	}

	target := filepath.Join(b.stagingDir, file)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return xerrors.Errorf("error creating staging directory: %w", err)
	}

	f, err := os.Create(target)
	if err != nil {
		return xerrors.Errorf("error creating '%s': %w", target, err)
	}

	_, err = io.Copy(f, resp.Body)
	if err := errors.Join(err, f.Close()); err != nil {
		return xerrors.Errorf("error writing '%s': %w", target, err)
	}
	return nil
}

// compareBackfillPhotos orders photos so that the ones most likely to be looked
// at come first. Slugs mostly increase over time, so within a directory reverse
// order is newest first. There are a lot of Twitter photos on a page that's
// rarely visited, so those go last.
func compareBackfillPhotos(a, b *backfillPhoto) int {
	isTwitter := func(p *backfillPhoto) int {
		if strings.HasPrefix(p.slug, "twitter/") {
			return 1
		}
		return 0
	}

	return cmp.Or(
		cmp.Compare(isTwitter(a), isTwitter(b)),
		cmp.Compare(path.Dir(b.slug), path.Dir(a.slug)),
		cmp.Compare(b.slug, a.slug),
	)
}

// sleep waits for a duration, returning false if the context was cancelled
// first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
