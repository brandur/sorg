// Package imageresize resizes images with ImageMagick, and optimizes the
// results with MozJPEG or pngquant when they're available.
package imageresize

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// MagickBin is the location of the `magick` binary that ships with ImageMagick.
// Must be set to resize images. See FindTools.
var MagickBin string

// MozJPEGBin is the location of the `cjpeg` binary that ships with MozJPEG (a
// JPEG optimizer). If set, JPEGs are optimized after they're resized.
var MozJPEGBin string

// PNGQuantBin is the location of the `pngquant` binary (a PNG optimizer). If
// set, PNGs are optimized after they're resized.
var PNGQuantBin string

// mozJPEGPaths are where MozJPEG's `cjpeg` is normally installed. It isn't
// looked for on PATH, because a `cjpeg` there is usually libjpeg-turbo's
// (Homebrew installs it for ImageMagick), which compresses less. Homebrew
// doesn't link MozJPEG's into its `bin` so that the two don't conflict.
var mozJPEGPaths = []string{
	"/opt/homebrew/opt/mozjpeg/bin/cjpeg",              // Homebrew on Apple silicon
	"/usr/local/opt/mozjpeg/bin/cjpeg",                 // Homebrew on Intel
	"/home/linuxbrew/.linuxbrew/opt/mozjpeg/bin/cjpeg", // Homebrew on Linux
	"/opt/mozjpeg/bin/cjpeg",                           // MozJPEG's own packages
}

// FindTools sets MagickBin, MozJPEGBin, and PNGQuantBin. Each is the given
// path if it's set, or otherwise wherever the tool is found: `magick` and
// `pngquant` on PATH, and MozJPEG where it's normally installed. A tool that
// isn't found is left unset.
func FindTools(magick, mozJPEG, pngQuant string) {
	MagickBin = cmp.Or(magick, lookPath("magick"))
	MozJPEGBin = mozJPEG
	if MozJPEGBin == "" {
		for _, path := range mozJPEGPaths {
			if _, err := os.Stat(path); err == nil {
				MozJPEGBin = path
				break
			}
		}
	}
	PNGQuantBin = cmp.Or(pngQuant, lookPath("pngquant"))
}

// MissingTools returns the tools that FindTools didn't find, like
// `MozJPEG (MOZJPEG_BIN)`, or nil if they were all found.
func MissingTools() []string {
	var missing []string
	if MagickBin == "" {
		missing = append(missing, "ImageMagick (MAGICK_BIN)")
	}
	if MozJPEGBin == "" {
		missing = append(missing, "MozJPEG (MOZJPEG_BIN)")
	}
	if PNGQuantBin == "" {
		missing = append(missing, "pngquant (PNGQUANT_BIN)")
	}
	return missing
}

// errMagickMissing is returned on trying to resize without ImageMagick.
var errMagickMissing = errors.New("resizing images needs ImageMagick: " +
	"install it with `brew install imagemagick`, or set MAGICK_BIN to its `magick` binary")

// CheckResize returns an error if images can't be resized because ImageMagick
// is missing, so that a caller can fail before doing work like downloading
// an image to resize.
func CheckResize() error {
	if MagickBin == "" {
		return errMagickMissing
	}
	return nil
}

func lookPath(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}

// CropSettings are how to crop an image depending on its proportions. Each is
// a ratio like "3:2", or empty for no crop.
type CropSettings struct {
	// Square is used for an image within 10% of square.
	Square string

	// Landscape is used for an image wider than it's tall.
	Landscape string

	// Portrait is used for an image taller than it's wide.
	Portrait string
}

// Gravity is where ImageMagick crops an image from, like `north` or
// `southeast`.
type Gravity string

// GravityCenter crops an image from its center, and is the default.
const GravityCenter Gravity = "center"

// Size is one size to resize an image to.
type Size struct {
	// Suffix is added to the image's name for this size, like `@2x`.
	Suffix string

	// Width is the size's width.
	Width int

	// Crop is how to crop the image, or nil for no crop.
	Crop *CropSettings
}

// Resize resizes an original image to each of sizes, which are named
// targetNoExt + a size's suffix + targetExt, like `content/photographs/123` +
// `@2x` + `.jpg`. An empty targetExt is the original's, and an empty gravity
// is GravityCenter.
//
// Each JPEG, PNG, or WebP also gets an AVIF version next to it, like `123@2x.avif`,
// for browsers that support it.
func Resize(ctx context.Context, original, targetNoExt, targetExt string, gravity Gravity, sizes []Size) error {
	if err := os.MkdirAll(filepath.Dir(targetNoExt), 0o755); err != nil {
		return fmt.Errorf("error creating directory: %w", err)
	}

	if targetExt == "" {
		targetExt = strings.ToLower(filepath.Ext(original))
	}
	if gravity == "" {
		gravity = GravityCenter
	}

	for _, size := range sizes {
		if err := resizeImage(ctx, original, targetNoExt+size.Suffix+targetExt, size.Width, size.Crop, gravity); err != nil {
			return fmt.Errorf("error resizing image '%s': %w", targetNoExt, err)
		}
	}
	return nil
}

// TargetExt returns the extension of the resized files for an original image
// at a URL or path, which is the same as the original's, except for HEIC,
// which isn't web friendly, so is converted to JPEG. That's also what feeds and
// newsletter emails get, because they don't use AVIF.
func TargetExt(original string) string {
	if u, err := url.Parse(original); err == nil {
		original = u.Path
	}

	ext := strings.ToLower(filepath.Ext(original))
	if ext == ".heic" {
		return ".jpg"
	}
	return ext
}

func resizeImage(ctx context.Context, source, target string, width int, crop *CropSettings, gravity Gravity) error {
	if err := CheckResize(); err != nil {
		return err
	}

	commandArgs := []string{
		source,
		"-auto-orient",
		"-format",
		"%[w] %[h]",
		"info:",
	}

	out, err := exec.CommandContext(ctx, MagickBin, commandArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("error running convert info command (out: '%s'): %w",
			string(out), err)
	}

	dimensions := strings.Split(string(out), " ")

	imageWidth, err := strconv.Atoi(dimensions[0])
	if err != nil {
		return fmt.Errorf("error converting width '%s' to integer: %w", dimensions[0], err)
	}

	imageHeight, err := strconv.Atoi(dimensions[1])
	if err != nil {
		return fmt.Errorf("error converting height '%s' to integer: %w", dimensions[1], err)
	}

	// Consider square if ratio of width to height within 10%
	ratio := float64(imageWidth) / float64(imageHeight)
	isSquare := ratio > 0.90 && ratio < 1.10

	var isLandscape bool
	var isPortrait bool
	if !isSquare {
		isLandscape = imageWidth > imageHeight
		isPortrait = imageWidth < imageHeight
	}

	var resizeErrOut bytes.Buffer
	var optimizeErrOut bytes.Buffer

	// This is a little awkward, but we start out with some shared arguments,
	// add a few conditional ones based on landscape versus portrait, then add
	// a few more shared arguments. The order of the pipeline is important in
	// ImageMagick, so this is necessary.
	resizeArgs := []string{
		MagickBin,
		source,
		"-auto-orient",
		"-gravity",
		string(gravity),
	}

	if crop != nil {
		switch {
		case isSquare && crop.Square != "":
			resizeArgs = append(
				resizeArgs,
				"-crop",
				crop.Square,
			)

		case isLandscape && crop.Landscape != "":
			resizeArgs = append(
				resizeArgs,
				"-crop",
				crop.Landscape,
			)

		case isPortrait && crop.Portrait != "":
			resizeArgs = append(
				resizeArgs,
				"-crop",
				crop.Portrait,
			)
		}
	}

	resizeArgs = append(
		resizeArgs,
		"-resize",
		fmt.Sprintf("%vx", width),
	)

	// Everything up to here is the same for an AVIF version.
	avifArgs := slices.Clone(resizeArgs)

	resizeArgs = append(resizeArgs, "-quality", "85")

	// The target's extension instead of the source's, because they're different
	// for an original like a HEIC.
	ext := strings.ToLower(filepath.Ext(target))

	// If we have mozjpeg then output to stdout and let it take in the resized
	// JPEG via pipe. Some for PNG. If not, then just resize to the target file
	// immediately.
	switch {
	case ext == ".jpg" && MozJPEGBin != "":
		resizeArgs = append(resizeArgs, "JPEG:-")
	case ext == ".png" && PNGQuantBin != "":
		resizeArgs = append(resizeArgs, "PNG:-")
	default:
		resizeArgs = append(resizeArgs, target)
	}

	//nolint:gosec
	resizeCmd := exec.CommandContext(ctx, resizeArgs[0], resizeArgs[1:]...)
	resizeCmd.Stderr = &resizeErrOut

	var optimizeCmd *exec.Cmd
	r, w := io.Pipe()
	if ext == ".jpg" && MozJPEGBin != "" {
		optimizeCmd = exec.CommandContext(ctx,
			MozJPEGBin,
			"-optimize",
			"-outfile",
			target,
			"-progressive",
		)
	} else if ext == ".png" && PNGQuantBin != "" {
		optimizeCmd = exec.CommandContext(ctx,
			PNGQuantBin,
			"--force", // overwrites an existing output file
			"--output",
			target,
			"-",
		)
	}

	if optimizeCmd != nil {
		optimizeCmd.Stderr = &optimizeErrOut

		resizeCmd.Stdout = w
		optimizeCmd.Stdin = r
	}

	if err := resizeCmd.Start(); err != nil {
		return fmt.Errorf("error starting resize command: %w", err)
	}

	if optimizeCmd != nil {
		if err := optimizeCmd.Start(); err != nil {
			return fmt.Errorf("error starting optimize command: %w", err)
		}
	}

	if err := resizeCmd.Wait(); err != nil {
		return fmt.Errorf("error resizing (stderr: %v): %w", resizeErrOut.String(), err)
	}

	w.Close()

	if optimizeCmd != nil {
		if err := optimizeCmd.Wait(); err != nil {
			return fmt.Errorf("error resizing: (stderr: %v): %w", optimizeErrOut.String(), err)
		}
	}

	if err := trimEXIFFile(target); err != nil {
		return err
	}

	if targetExt := filepath.Ext(target); slices.Contains([]string{".jpg", ".jpeg", ".png", ".webp"}, targetExt) {
		if err := makeAVIF(ctx, avifArgs, target, strings.TrimSuffix(target, targetExt)+".avif"); err != nil {
			// Or the photo would look finished, and never get an AVIF.
			os.Remove(target)
			return err
		}
	}
	return nil
}

// avifQuality is about as good as a JPEG of ours, at half the size. Differences
// only show when zoomed in a long way. It's not comparable to JPEG's quality.
const avifQuality = "55"

// avifQualityPNG is for a PNG, which is probably a screenshot. Text needs a
// little more to stay as sharp, and is still about a quarter of the PNG's size.
// A lossless AVIF would be bigger than the PNG.
const avifQualityPNG = "65"

// makeAVIF makes the AVIF version of a resized image. It's made from the
// original instead of the resized one for better quality, with a command that
// starts with resizeCommand. Its EXIF metadata is the resized image's, because
// that's already been trimmed.
//
// None is made for an image with a color profile that isn't for RGB, like a
// grayscale one. ImageMagick keeps the profile but writes the AVIF in color, and
// Chrome refuses to show an image whose profile doesn't match.
func makeAVIF(ctx context.Context, resizeCommand []string, resizedPath, target string) error {
	resized, err := os.ReadFile(resizedPath)
	if err != nil {
		return fmt.Errorf("error reading resized image: %w", err)
	}

	args := append(slices.Clone(resizeCommand[1:]), "+profile", "exif")
	exif := findEXIF(resized)
	if exif != nil {
		// ImageMagick ignores EXIF read from a file unless it's called APP1,
		// which is the kind of JPEG segment that it's normally in.
		args = append(args, "-profile", "APP1:-")
	}
	if filepath.Ext(resizedPath) == ".png" {
		// Full resolution color, or colored text is blurry.
		args = append(args, "-define", "heic:chroma=444", "-quality", avifQualityPNG)
	} else {
		args = append(args, "-quality", avifQuality)
	}
	args = append(args, "avif:"+target)

	cmd := exec.CommandContext(ctx, resizeCommand[0], args...) //nolint:gosec // from configuration
	cmd.Stdin = bytes.NewReader(exif)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.Remove(target)
		return fmt.Errorf("error making AVIF (out: '%s'): %w", string(out), err)
	}

	// Checked here instead of in the resized image because a PNG's is compressed.
	avif, err := os.ReadFile(target)
	if err != nil {
		return fmt.Errorf("error reading AVIF: %w", err)
	}
	if !hasRGBProfile(avif) {
		if err := os.Remove(target); err != nil {
			return fmt.Errorf("error removing AVIF: %w", err)
		}
	}
	return nil
}

// hasRGBProfile returns whether an image's color profile is for RGB, or it
// doesn't have one.
func hasRGBProfile(data []byte) bool {
	// Every profile has this signature at byte 36 of its header, and the
	// color space that it's for at byte 16.
	pos := bytes.Index(data, []byte("acsp"))
	return pos < 36 || string(data[pos-20:pos-16]) == "RGB "
}
