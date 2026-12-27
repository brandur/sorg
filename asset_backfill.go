package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
)

const (
	// Number of assets whose files are moved into place together. See
	// assetBackfiller.fetchBatch.
	assetBackfillBatchSize = 100

	// Number of files to download at once. Kept modest so that a backfill
	// doesn't saturate a connection that's also being used for other things.
	assetBackfillConcurrency = 8

	// How long to wait for more assets to be added before starting work.
	assetBackfillQuiesceTime = 1 * time.Second

	// Bounds for exponential backoff after a failure like being offline.
	assetBackfillRetryInitial = 1 * time.Minute
	assetBackfillRetryLimit   = 30 * time.Minute
)

// errAssetNotPublished is returned when an asset was thought to be published,
// but production doesn't have a file for it.
var errAssetNotPublished = errors.New("asset not found in production")

// The active backfillers for each asset kind, or nil when backfilling isn't
// enabled, which is the case for everything except `sorg loop`.
var (
	photoBackfill *assetBackfiller
	videoBackfill *assetBackfiller
)

// assetBackfiller downloads files of one asset kind (like resized photos) that
// are missing locally from production. Because they're downloaded from
// production, they've already been made, so this needs no ImageMagick.
//
// A build skips assets that production already has (see publishedAssets).
// That's all CI needs, but it leaves a fresh checkout without them. A
// backfiller fills those in from the background so that the build never waits
// on it.
type assetBackfiller struct {
	baseURL string
	client  *http.Client
	dir     string
	log     builder.LoggerInterface
	name    string

	// published tells which optional files production has. Without it, none
	// are downloaded.
	published *publishedAssets

	// stagingDir holds a fresh staging directory for each batch, so that two
	// processes backfilling at once (like two build loops) never share files.
	stagingDir string

	// Signals that something's been added to pending.
	wake chan struct{}

	mu      sync.Mutex
	known   map[string]struct{}
	pending []*backfillAsset
}

// backfillAsset is an asset which may need its files downloaded.
type backfillAsset struct {
	// slug is the asset's path relative to its kind's directory, without an
	// extension. e.g. `sequences/112`.
	slug string

	// files are the paths of each of the asset's files (like each size of a
	// photo) relative to its kind's directory. e.g.
	// `sequences/112_large@2x.jpg`.
	files []string

	// optional is whether files are extras that production may not have, like
	// a photo's AVIF versions. They're only downloaded if it's known to.
	optional bool
}

// newAssetBackfiller makes a backfiller for the asset kind called name (used
// in logs), which downloads files from baseURL into dir.
func newAssetBackfiller(log builder.LoggerInterface, name, baseURL, dir, stagingDir string) *assetBackfiller {
	return &assetBackfiller{
		baseURL:    baseURL,
		client:     &http.Client{Timeout: 2 * time.Minute},
		dir:        dir,
		known:      make(map[string]struct{}),
		log:        log,
		name:       name,
		stagingDir: stagingDir,
		wake:       make(chan struct{}, 1),
	}
}

// startAssetBackfill starts backfilling assets discovered by the build loop.
func startAssetBackfill() {
	start := func(kind assetKind, published *publishedAssets) *assetBackfiller {
		b := newAssetBackfiller(getLog(), kind.name, kind.baseURL(),
			filepath.Join(".", "content", kind.dir),
			filepath.Join(common.TempDir, "backfill-"+kind.dir))
		b.published = published
		go b.run(context.Background())
		return b
	}

	photoBackfill = start(assetKindPhotos, photoPublished)
	videoBackfill = start(assetKindVideos, videoPublished)
}

// add tells the backfiller about a published asset that's missing files
// locally. slug is the asset's path relative to its kind's directory without
// an extension, and files are its files relative to the same. It may be called
// for the same asset on every build loop until its files arrive, so it does as
// little as possible and leaves looking at the filesystem to the background.
// Safe to call on a nil backfiller.
func (b *assetBackfiller) add(slug string, files []string) {
	b.addAsset(&backfillAsset{slug: slug, files: files})
}

// addOptional is like add, but for extra files that production may not have.
func (b *assetBackfiller) addOptional(slug string, files []string) {
	b.addAsset(&backfillAsset{slug: slug, files: files, optional: true})
}

func (b *assetBackfiller) addAsset(asset *backfillAsset) {
	if b == nil || len(asset.files) < 1 {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	key := asset.slug
	if asset.optional {
		key += " (optional)"
	}
	if _, ok := b.known[key]; ok {
		return
	}
	b.known[key] = struct{}{}

	b.pending = append(b.pending, asset)

	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// run backfills assets as they're added until the context is cancelled.
func (b *assetBackfiller) run(ctx context.Context) {
	retryDelay := assetBackfillRetryInitial

	for {
		select {
		case <-ctx.Done():
			return
		case <-b.wake:
		}

		// Let the build finish adding assets so they can be ordered together.
		if !sleep(ctx, assetBackfillQuiesceTime) {
			return
		}

		for {
			err := b.fetchPending(ctx)
			if err == nil {
				retryDelay = assetBackfillRetryInitial
				break
			}

			b.log.Errorf("Backfill (%s): will retry in %v: %v", b.name, retryDelay, err)
			if !sleep(ctx, retryDelay) {
				return
			}
			retryDelay = min(retryDelay*2, assetBackfillRetryLimit)
		}
	}
}

// fetchPending downloads files for all pending assets that need them. If it
// fails, assets that weren't finished are left pending.
func (b *assetBackfiller) fetchPending(ctx context.Context) error {
	b.mu.Lock()
	assets := b.pending
	b.pending = nil
	b.mu.Unlock()

	assets = b.missing(ctx, assets)
	if len(assets) < 1 {
		return nil
	}

	slices.SortFunc(assets, compareBackfillAssets)

	b.log.Infof("Backfill (%s): fetching %d asset(s) from production in the background", b.name, len(assets))

	var numDone int
	for batch := range slices.Chunk(assets, assetBackfillBatchSize) {
		if err := b.fetchBatch(ctx, batch); err != nil {
			b.mu.Lock()
			b.pending = append(b.pending, assets[numDone:]...)
			b.mu.Unlock()
			return err
		}

		numDone += len(batch)
		b.log.Infof("Backfill (%s): %d/%d asset(s) done", b.name, numDone, len(assets))
	}

	return nil
}

// missing reduces assets to those which don't have all their files, and their
// files to the ones that are missing. Optional files that production isn't known
// to have aren't missing.
func (b *assetBackfiller) missing(ctx context.Context, assets []*backfillAsset) []*backfillAsset {
	var missing []*backfillAsset
	for _, asset := range assets {
		files := slices.DeleteFunc(slices.Clone(asset.files), func(file string) bool {
			return fileutil.Exists(filepath.Join(b.dir, file)) ||
				asset.optional && (b.published == nil || !b.published.has(ctx, []string{file}))
		})
		if len(files) > 0 {
			missing = append(missing, &backfillAsset{slug: asset.slug, files: files, optional: asset.optional})
		}
	}
	return missing
}

// fetchBatch downloads files for a set of assets to a staging directory, then
// moves them all into place.
//
// Staging means that an interrupted download never leaves a partial file that
// looks like a finished one. Moving files as a group is because the build loop
// watches top level asset directories like photographs (for `_meta.toml`),
// and would otherwise rebuild for each one.
func (b *assetBackfiller) fetchBatch(ctx context.Context, assets []*backfillAsset) error {
	if err := os.MkdirAll(b.stagingDir, 0o755); err != nil {
		return fmt.Errorf("error creating staging directory: %w", err)
	}
	stagingDir, err := os.MkdirTemp(b.stagingDir, "batch-*")
	if err != nil {
		return fmt.Errorf("error creating staging directory: %w", err)
	}
	defer os.RemoveAll(stagingDir)

	var (
		errs   []error
		mu     sync.Mutex
		sem    = make(chan struct{}, assetBackfillConcurrency)
		staged []string
		wg     sync.WaitGroup
	)

	for _, asset := range assets {
		for _, file := range asset.files {
			sem <- struct{}{}
			wg.Go(func() {
				defer func() { <-sem }()

				err := b.fetchFile(ctx, stagingDir, file)

				mu.Lock()
				defer mu.Unlock()

				switch {
				case errors.Is(err, errAssetNotPublished):
					// Retrying won't help, so report it and move on.
					b.log.Errorf("Backfill (%s): %s was thought to be published, but production doesn't have %s",
						b.name, asset.slug, file)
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
		target := filepath.Join(b.dir, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("error creating asset directory: %w", err)
		}
		if err := os.Rename(filepath.Join(stagingDir, file), target); err != nil {
			return fmt.Errorf("error moving asset into place: %w", err)
		}
	}

	if len(errs) > 0 {
		// They're likely all the same problem, so one is enough.
		return fmt.Errorf("%d file(s) failed, including: %w", len(errs), errs[0])
	}
	return nil
}

// fetchFile downloads a single file to a batch's staging directory.
func (b *assetBackfiller) fetchFile(ctx context.Context, stagingDir, file string) error {
	fileURL, err := url.JoinPath(b.baseURL, filepath.ToSlash(file)) //nolint:gosec // file is the site's own asset path
	if err != nil {
		return fmt.Errorf("error building asset URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return fmt.Errorf("error creating request: %w", err)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("error fetching asset: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return errAssetNotPublished
	default:
		return fmt.Errorf("unexpected status code fetching '%s': %d", fileURL, resp.StatusCode)
	}

	target := filepath.Join(stagingDir, file)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("error creating staging directory: %w", err)
	}

	f, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("error creating '%s': %w", target, err)
	}

	_, err = io.Copy(f, resp.Body)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("error writing '%s': %w", target, err)
	}
	return nil
}

// compareBackfillAssets orders assets so that the ones most likely to be looked
// at come first. Slugs mostly increase over time, so within a directory reverse
// order is newest first. There are a lot of Twitter photos on a page that's
// rarely visited, so those go last, except for optional files, which wait for
// everything else.
func compareBackfillAssets(a, b *backfillAsset) int {
	isOptional := func(p *backfillAsset) int {
		if p.optional {
			return 1
		}
		return 0
	}
	isTwitter := func(p *backfillAsset) int {
		if strings.HasPrefix(p.slug, "twitter/") {
			return 1
		}
		return 0
	}

	return cmp.Or(
		cmp.Compare(isOptional(a), isOptional(b)),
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
