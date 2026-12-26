package imageresize

import (
	"os"
	"testing"

	assert "github.com/stretchr/testify/require"
)

func init() {
	FindTools(os.Getenv("MAGICK_BIN"), os.Getenv("MOZJPEG_BIN"), os.Getenv("PNGQUANT_BIN"))
}

// requireTool skips a test that needs a tool that isn't installed, except in
// CI, which is expected to have every tool, so fails instead.
func requireTool(t *testing.T, bin, name string) {
	t.Helper()
	if bin != "" {
		return
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("%s not found, but CI should have it", name)
	}
	t.Skipf("%s not found; skipping", name)
}

func TestFindTools(t *testing.T) {
	oldMagick, oldMozJPEG, oldPNGQuant := MagickBin, MozJPEGBin, PNGQuantBin
	t.Cleanup(func() { MagickBin, MozJPEGBin, PNGQuantBin = oldMagick, oldMozJPEG, oldPNGQuant })

	FindTools("/x/magick", "/x/cjpeg", "/x/pngquant")
	assert.Equal(t, "/x/magick", MagickBin)
	assert.Equal(t, "/x/cjpeg", MozJPEGBin)
	assert.Equal(t, "/x/pngquant", PNGQuantBin)
	assert.Empty(t, MissingTools())
	assert.NoError(t, CheckResize())

	MagickBin, MozJPEGBin, PNGQuantBin = "", "", ""
	assert.Equal(t, []string{"ImageMagick (MAGICK_BIN)", "MozJPEG (MOZJPEG_BIN)", "pngquant (PNGQUANT_BIN)"},
		MissingTools())
	assert.ErrorIs(t, CheckResize(), errMagickMissing)
	assert.ErrorIs(t, resizeImage(t.Context(), "./testdata/square.jpg", t.TempDir()+"/out.jpg",
		100, nil, GravityCenter), errMagickMissing)
}

func TestResizeImageJPEG(t *testing.T) {
	requireTool(t, MagickBin, "ImageMagick")
	requireTool(t, MozJPEGBin, "MozJPEG")

	d, _ := os.Getwd()
	t.Logf("pwd = %v\n", d)

	tmpfile, err := os.CreateTemp(t.TempDir(), "resized_image_jpeg")
	assert.NoError(t, err)
	defer os.Remove(tmpfile.Name())

	err = resizeImage(t.Context(), "./testdata/square.jpg", tmpfile.Name(),
		100, nil, GravityCenter)
	assert.NoError(t, err)
}

func TestResizeImageJPEG_NoMozJPEG(t *testing.T) {
	requireTool(t, MagickBin, "ImageMagick")

	oldBin := MozJPEGBin
	MozJPEGBin = ""
	defer func() {
		MozJPEGBin = oldBin
	}()

	d, _ := os.Getwd()
	t.Logf("pwd = %v\n", d)

	tmpfile, err := os.CreateTemp(t.TempDir(), "resized_image_jpeg_no_mozjpeg")
	assert.NoError(t, err)
	defer os.Remove(tmpfile.Name())

	err = resizeImage(t.Context(), "./testdata/square.jpg", tmpfile.Name(),
		100, nil, GravityCenter)
	assert.NoError(t, err)
}

func TestResizeImagePNG(t *testing.T) {
	requireTool(t, MagickBin, "ImageMagick")
	requireTool(t, PNGQuantBin, "pngquant")

	d, _ := os.Getwd()
	t.Logf("pwd = %v\n", d)

	tmpfile, err := os.CreateTemp(t.TempDir(), "resized_image_png")
	assert.NoError(t, err)
	defer os.Remove(tmpfile.Name())

	err = resizeImage(t.Context(), "./testdata/sample.png", tmpfile.Name(),
		100, nil, GravityCenter)
	assert.NoError(t, err)
}

func TestResizeImagePNG_NoPNGQuant(t *testing.T) {
	requireTool(t, MagickBin, "ImageMagick")

	oldBin := PNGQuantBin
	PNGQuantBin = ""
	defer func() {
		PNGQuantBin = oldBin
	}()

	d, _ := os.Getwd()
	t.Logf("pwd = %v\n", d)

	tmpfile, err := os.CreateTemp(t.TempDir(), "resized_image_png_no_pngquant")
	assert.NoError(t, err)
	defer os.Remove(tmpfile.Name())

	err = resizeImage(t.Context(), "./testdata/sample.png", tmpfile.Name(),
		100, nil, GravityCenter)
	assert.NoError(t, err)
}

func TestTargetExt(t *testing.T) {
	assert.Equal(t, ".jpg", TargetExt("https://example.com/image.jpg"))
	assert.Equal(t, ".jpg", TargetExt("https://example.com/image.JPG?dl=1"))
	assert.Equal(t, ".webp", TargetExt("https://example.com/image.HEIC?dl=1"))
	assert.Equal(t, ".png", TargetExt("content/image.png"))
	assert.Empty(t, TargetExt("https://example.com/image"))
}
