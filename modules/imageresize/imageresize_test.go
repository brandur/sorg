package imageresize

import (
	"os"
	"testing"

	assert "github.com/stretchr/testify/require"
)

func init() {
	MagickBin = os.Getenv("MAGICK_BIN")
	if MagickBin == "" {
		panic("set MAGICK_BIN env to the location of ImageMagick")
	}

	MozJPEGBin = os.Getenv("MOZJPEG_BIN")
	PNGQuantBin = os.Getenv("PNGQUANT_BIN")
}

func TestResizeImageJPEG(t *testing.T) {
	if MozJPEGBin == "" {
		t.Logf("MOZ_JPEG_BIN not set; skipping full JPEG resize test")
		return
	}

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
	if MozJPEGBin == "" {
		t.Logf("PNGQUANT_BIN not set; skipping full PNG resize test")
		return
	}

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
