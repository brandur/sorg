package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/imageresize"
	"github.com/brandur/sorg/internal/quantified"
)

// Fetching assets from their originals: photos, which are resized, and videos.
// Both are skipped when production already has them (see publishedAssets).

var cropDefault = &imageresize.CropSettings{Portrait: "2:3", Landscape: "3:2"}

var defaultPhotoSizes = []imageresize.Size{
	{Suffix: "", Width: 333, Crop: cropDefault},
	{Suffix: "@2x", Width: 667, Crop: cropDefault},
	{Suffix: "_large", Width: 1500, Crop: cropDefault},
	{Suffix: "_large@2x", Width: 3000, Crop: cropDefault},
}

var defaultPhotoSizesNoCrop = []imageresize.Size{
	{Suffix: "", Width: 333},
	{Suffix: "@2x", Width: 667},
	{Suffix: "_large", Width: 1500},
	{Suffix: "_large@2x", Width: 3000},
}

var twitterPhotoSizes = []imageresize.Size{
	{Suffix: "", Width: 550},
	{Suffix: "@2x", Width: 1100},
}

// Photos whose resized files are all known to exist locally, keyed by their
// path without an extension. Lets a build loop skip checking the filesystem for
// them again. Deleting a photo's files needs a restart to have them remade.
var photosComplete sync.Map

// Videos known to exist locally, keyed by their path. Like photosComplete.
var videosComplete sync.Map

// Fetches and resizes an image, unless that's already been done. All photos
// should go through here.
//
// A photo that has all its resized files locally is done. Otherwise, if it's
// already published to production, it doesn't need to be made again: `sorg
// loop` downloads its files in the background, and `sorg build` skips it,
// because nothing it builds needs the files. Only a photo that production
// doesn't have is fetched from its original URL and resized. See
// docs/photographs.md.
func fetchAndResizeImage(c *builder.Context,
	u *url.URL, targetDir, targetSlug, targetExt string,
	gravity imageresize.Gravity, sizes []imageresize.Size,
) (bool, error) {
	targetNoExt := filepath.Join(targetDir, targetSlug)

	suffixes := make([]string, len(sizes))
	for i, size := range sizes {
		suffixes[i] = size.Suffix + targetExt
	}

	return makePhoto(context.Background(), c, targetNoExt, suffixes, func(ctx context.Context) error {
		original, err := downloadTemp(ctx, u)
		if err != nil {
			return fmt.Errorf("error fetching original: %w", err)
		}
		defer os.Remove(original)

		return imageresize.Resize(ctx, original, targetNoExt, targetExt, gravity, sizes)
	})
}

// makePhoto calls makeFiles to make the files of a photo, which are targetNoExt
// plus each of suffixes, unless they already exist locally or are published.
func makePhoto(ctx context.Context, c *builder.Context, targetNoExt string, suffixes []string, makeFiles func(ctx context.Context) error) (bool, error) {
	if _, ok := photosComplete.Load(targetNoExt); ok {
		return false, nil
	}

	photosDir := filepath.Join(c.SourceDir, "content", assetKindPhotos.dir)
	slug, err := filepath.Rel(photosDir, targetNoExt)
	if err != nil || strings.HasPrefix(slug, "..") {
		return false, fmt.Errorf("photo '%s' isn't in the photographs directory", targetNoExt)
	}

	var files []string
	complete := true
	for i, suffix := range suffixes {
		files = append(files, slug+suffix)
		if complete && !fileutil.Exists(filepath.Join(photosDir, files[i])) {
			complete = false
		}
	}
	if complete {
		photosComplete.Store(targetNoExt, struct{}{})
		photoBackfill.addOptional(slug, avifFiles(files))
		return false, nil
	}

	switch photoPublished.status(ctx, files) {
	case assetStatusPublished:
		photoBackfill.add(slug, files)
		photoBackfill.addOptional(slug, avifFiles(files))
		return false, nil

	case assetStatusUnknown:
		// Probably offline, which would make fetching the original fail too.
		// The next build tries again.
		c.Log.Infof("Skipping photo '%s' because it's unknown whether it's published", slug)
		return false, nil

	case assetStatusUnpublished:
	}

	if err := imageresize.CheckResize(); err != nil {
		return true, fmt.Errorf("can't make photo '%s': %w", slug, err)
	}

	if err := makeFiles(ctx); err != nil {
		return true, fmt.Errorf("error making photo '%s': %w", slug, err)
	}

	photosComplete.Store(targetNoExt, struct{}{})
	return true, nil
}

// avifFiles returns the names of the AVIF versions of a photo's files, which
// may not exist. A photo is finished without them.
func avifFiles(files []string) []string {
	var avifs []string
	for _, file := range files {
		if avif, ok := avifName(file); ok {
			avifs = append(avifs, avif)
		}
	}
	return avifs
}

func fetchAndResizePhoto(c *builder.Context, targetDir string, photo *Photo) (bool, error) {
	u, err := url.Parse(photo.OriginalImageURL)
	if err != nil {
		return false, fmt.Errorf("bad URL for photo '%s': %w", photo.Slug, err)
	}

	sizes := defaultPhotoSizes
	if photo.NoCrop {
		sizes = defaultPhotoSizesNoCrop
	}

	return fetchAndResizeImage(c, u, targetDir, photo.Slug, photo.TargetExt(),
		imageresize.Gravity(photo.CropGravity), sizes)
}

func fetchAndResizeDownloadedImage(c *builder.Context,
	targetDir string, image *downloadedImage,
) (bool, error) {
	base := filepath.Base(image.Slug)
	dir := targetDir + filepath.Dir(image.Slug)

	crop := cropDefault
	if image.Uncropped {
		crop = nil
	}

	return fetchAndResizeImage(c, image.URL, dir, base, image.targetExt(), imageresize.GravityCenter,
		[]imageresize.Size{
			{Suffix: "", Width: image.Width, Crop: crop},
			{Suffix: "@2x", Width: image.Width * 2, Crop: crop},
		})
}

func fetchAndResizePhotoOther(c *builder.Context, targetDir string, photo *Photo) (bool, error) {
	if photo.CropWidth == 0 {
		return false, fmt.Errorf("need `crop_width` specified for photo '%s'", photo.Slug)
	}

	u, err := url.Parse(photo.OriginalImageURL)
	if err != nil {
		return false, fmt.Errorf("bad URL for photo '%s'", photo.Slug)
	}

	return fetchAndResizeImage(c, u, targetDir, photo.Slug, photo.TargetExt(),
		imageresize.Gravity(photo.CropGravity),
		[]imageresize.Size{
			{Suffix: "", Width: photo.CropWidth},
			{Suffix: "@2x", Width: photo.CropWidth * 2},
		})
}

func fetchAndResizePhotoTwitter(c *builder.Context, targetDir string,
	tweet *quantified.Tweet, media *quantified.TweetEntitiesMedia,
) (bool, error) {
	u, err := url.Parse(media.URL)
	if err != nil {
		return false, fmt.Errorf("bad URL for Twitter photo '%v': %w", media.ID, err)
	}

	slug := fmt.Sprintf("%v-%v", tweet.ID, media.ID)

	return fetchAndResizeImage(c, u, targetDir, slug, imageresize.TargetExt(media.URL),
		imageresize.GravityCenter, twitterPhotoSizes)
}

// Fetches a video from its original URL, unless that's already been done.
//
// Like photos (see fetchAndResizeImage), a video that exists locally is done.
// Otherwise, if it's already published to production, it doesn't need to be
// fetched again: `sorg loop` downloads it from production in the background,
// and `sorg build` skips it, because nothing it builds needs the file. Only a
// video that production doesn't have is fetched from its original URL. See
// docs/photographs.md.
//
// TODO: May want to eventually support non-manual video cutting.
func fetchVideo(ctx context.Context, c *builder.Context, targetDir string, videoURL string) (bool, error) {
	u, err := url.Parse(videoURL)
	if err != nil {
		return false, fmt.Errorf("bad URL for video '%s': %w", videoURL, err)
	}

	target := filepath.Join(targetDir, filepath.Base(u.Path))
	if _, ok := videosComplete.Load(target); ok {
		return false, nil
	}
	if fileutil.Exists(target) {
		videosComplete.Store(target, struct{}{})
		return false, nil
	}

	videosDir := filepath.Join(c.SourceDir, "content", assetKindVideos.dir)
	file, err := filepath.Rel(videosDir, target)
	if err != nil || strings.HasPrefix(file, "..") {
		return false, fmt.Errorf("video '%s' isn't in the videos directory", target)
	}
	file = filepath.ToSlash(file)

	switch videoPublished.status(ctx, []string{file}) {
	case assetStatusPublished:
		videoBackfill.add(file, []string{file})
		return false, nil

	case assetStatusUnknown:
		// Probably offline, which would make fetching the original fail too.
		// The next build tries again.
		c.Log.Infof("Skipping video '%s' because it's unknown whether it's published", file)
		return false, nil

	case assetStatusUnpublished:
	}

	download, err := downloadTemp(ctx, u)
	if err != nil {
		return false, err
	}
	defer os.Remove(download) // no-op after a successful rename

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, fmt.Errorf("error creating directory: %w", err)
	}
	if err := os.Rename(download, target); err != nil {
		return false, fmt.Errorf("error moving download into place at '%s': %w", target, err)
	}

	videosComplete.Store(target, struct{}{})
	return true, nil
}

// Downloads a URL to a new file in the temporary directory, and returns its
// path. The file has the same extension as the URL's path, which tools like
// ImageMagick use to tell its format. On an error, no file is left behind, so
// a failed download never leaves a partial file that looks like a finished
// one.
//
// The temporary directory is on the same filesystem as the project, so a
// finished download can be renamed into place.
func downloadTemp(ctx context.Context, u *url.URL) (string, error) {
	if err := os.MkdirAll(common.TempDir, 0o755); err != nil {
		return "", fmt.Errorf("error creating directory: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("error creating request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("error fetching '%s': %w", u.String(), err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code fetching '%s': %d",
			u.String(), resp.StatusCode)
	}

	f, err := os.CreateTemp(common.TempDir, "download-*"+strings.ToLower(filepath.Ext(u.Path)))
	if err != nil {
		return "", fmt.Errorf("error creating temporary file: %w", err)
	}

	_, err = io.Copy(f, resp.Body)
	if err := errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name()) //nolint:gosec // a file just made by os.CreateTemp
		return "", fmt.Errorf("error downloading '%s': %w", u.String(), err)
	}

	return f.Name(), nil
}
