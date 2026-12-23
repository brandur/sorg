// Package imageresize resizes images with ImageMagick, and optimizes the
// results with MozJPEG or pngquant when they're available.
package imageresize

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/xerrors"

	"github.com/brandur/sorg/modules/fileutil"
)

// MagickBin is the location of the `magick` binary that ships with ImageMagick.
// Must be set to resize images.
var MagickBin string

// MozJPEGBin is the location of the `cjpeg` binary that ships with MozJPEG (a
// JPEG optimizer). If set, JPEGs are optimized after they're resized.
var MozJPEGBin string

// PNGQuantBin is the location of the `pngquant` binary (a PNG optimizer). If
// set, PNGs are optimized after they're resized.
var PNGQuantBin string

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
func Resize(ctx context.Context, original, targetNoExt, targetExt string, gravity Gravity, sizes []Size) error {
	if err := fileutil.EnsureDir(filepath.Dir(targetNoExt)); err != nil {
		return err
	}

	if targetExt == "" {
		targetExt = strings.ToLower(filepath.Ext(original))
	}
	if gravity == "" {
		gravity = GravityCenter
	}

	for _, size := range sizes {
		if err := resizeImage(ctx, original, targetNoExt+size.Suffix+targetExt, size.Width, size.Crop, gravity); err != nil {
			return xerrors.Errorf("error resizing image '%s': %w", targetNoExt, err)
		}
	}
	return nil
}

// TargetExt returns the extension of the resized files for an original image
// at a URL or path, which is the same as the original's, except for HEIC,
// which isn't web friendly, so is converted to WebP.
func TargetExt(original string) string {
	if u, err := url.Parse(original); err == nil {
		original = u.Path
	}

	ext := strings.ToLower(filepath.Ext(original))
	if ext == ".heic" {
		return ".webp"
	}
	return ext
}

func resizeImage(ctx context.Context, source, target string, width int, crop *CropSettings, gravity Gravity) error {
	if MagickBin == "" {
		return xerrors.Errorf("imageresize.MagickBin must be configured for image resizing")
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
		return xerrors.Errorf("error running convert info command (out: '%s'): %w",
			string(out), err)
	}

	dimensions := strings.Split(string(out), " ")

	imageWidth, err := strconv.Atoi(dimensions[0])
	if err != nil {
		return xerrors.Errorf("error converting width '%s' to integer: %w", dimensions[0], err)
	}

	imageHeight, err := strconv.Atoi(dimensions[1])
	if err != nil {
		return xerrors.Errorf("error converting height '%s' to integer: %w", dimensions[1], err)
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
		"convert",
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
		"-quality",
		"85",
	)

	ext := strings.ToLower(filepath.Ext(source))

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
		return xerrors.Errorf("error starting resize command: %w", err)
	}

	if optimizeCmd != nil {
		if err := optimizeCmd.Start(); err != nil {
			return xerrors.Errorf("error starting optimize command: %w", err)
		}
	}

	if err := resizeCmd.Wait(); err != nil {
		return xerrors.Errorf("error resizing (stderr: %v): %w", resizeErrOut.String(), err)
	}

	w.Close()

	if optimizeCmd != nil {
		if err := optimizeCmd.Wait(); err != nil {
			return xerrors.Errorf("error resizing: (stderr: %v): %w", optimizeErrOut.String(), err)
		}
	}

	return nil
}
