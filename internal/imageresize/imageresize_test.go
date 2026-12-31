package imageresize

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func TestResize_AVIF(t *testing.T) {
	requireTool(t, MagickBin, "ImageMagick")

	// Give an original EXIF like a camera's.
	original, err := os.ReadFile("./testdata/landscape.jpg")
	assert.NoError(t, err)
	var (
		exif = append(slices.Clone(exifPrefix), testEXIF(binary.LittleEndian)...)
		data = append(slices.Clone(original[:2]), 0xff, jpegMarkerAPP1)
	)
	data = binary.BigEndian.AppendUint16(data, uint16(len(exif)+2)) //nolint:gosec // small
	data = append(append(data, exif...), original[2:]...)

	var (
		dir    = t.TempDir()
		source = filepath.Join(dir, "original.jpg")
	)
	assert.NoError(t, os.WriteFile(source, data, 0o600)) //nolint:gosec // temporary directory

	for _, tt := range []struct{ source, targetExt string }{
		{source, ".jpg"},
		{source, ".webp"},
		{"./testdata/landscape.jpg", ".jpg"}, // without EXIF
		{"./testdata/sample.png", ".png"},
	} {
		// A new directory each time so that nothing's left from the last.
		target := filepath.Join(t.TempDir(), "resized")
		assert.NoError(t, Resize(t.Context(), tt.source, target, tt.targetExt, "", []Size{
			{Suffix: "", Width: 50, Crop: &CropSettings{Landscape: "3:2"}},
			{Suffix: "@2x", Width: 100},
		}))

		for _, suffix := range []string{"", "@2x"} {
			identify := func(ext string) string {
				out, err := exec.CommandContext(t.Context(), MagickBin, "identify", "-format", "%w %h", target+suffix+ext).Output() //nolint:gosec // from configuration
				assert.NoError(t, err)
				return string(out)
			}
			assert.Equal(t, identify(tt.targetExt), identify(".avif"))

			avif, err := os.ReadFile(target + suffix + ".avif")
			assert.NoError(t, err)
			assert.Equal(t, "ftypavif", string(avif[4:12]))
			if tt.source == source {
				requireTrimmedEXIF(t, avif)
			}
		}
	}

	// One with a grayscale profile doesn't get one, even in a PNG, which
	// compresses it.
	data = make([]byte, 420)
	binary.BigEndian.PutUint32(data, 420)
	copy(data[8:], "\x02\x40\x00\x00mntrGRAYXYZ ")
	copy(data[36:], "acsp")
	copy(data[68:], "\x00\x00\xf6\xd6\x00\x01\x00\x00\x00\x00\xd3\x2d")      // D50
	copy(data[128:], "\x00\x00\x00\x01wtpt\x00\x00\x00\x90\x00\x00\x00\x14") // its only tag
	copy(data[144:], "XYZ \x00\x00\x00\x00\x00\x00\xf6\xd6\x00\x01\x00\x00\x00\x00\xd3\x2d")
	for i := range 256 { // unused, but libpng rejects a profile that compresses to too little
		data[164+i] = byte(i)
	}
	profile := filepath.Join(dir, "gray.icc")
	assert.NoError(t, os.WriteFile(profile, data, 0o600))
	for _, ext := range []string{".jpg", ".png"} {
		gray := filepath.Join(dir, "gray"+ext)
		out, err := exec.CommandContext(t.Context(), MagickBin, "-size", "100x60", "gradient:", "-colorspace", "Gray", "-profile", profile, gray).CombinedOutput()
		assert.NoError(t, err, string(out))

		target := filepath.Join(t.TempDir(), "resized")
		assert.NoError(t, Resize(t.Context(), gray, target, "", "", []Size{{Width: 50}}))
		assert.FileExists(t, target+ext)
		assert.NoFileExists(t, target+".avif")
	}
}

func TestHasRGBProfile(t *testing.T) {
	profile := func(colorSpace string) []byte {
		header := make([]byte, 128)
		copy(header[16:], colorSpace)
		copy(header[36:], "acsp")
		return append([]byte("something before it"), header...)
	}

	assert.True(t, hasRGBProfile(nil))
	assert.True(t, hasRGBProfile([]byte("acsp"))) // too early to be a profile
	assert.True(t, hasRGBProfile(profile("RGB ")))
	assert.False(t, hasRGBProfile(profile("GRAY")))
	assert.False(t, hasRGBProfile(profile("CMYK")))
}

func TestTargetExt(t *testing.T) {
	assert.Equal(t, ".jpg", TargetExt("https://example.com/image.jpg"))
	assert.Equal(t, ".jpg", TargetExt("https://example.com/image.JPG?dl=1"))
	assert.Equal(t, ".jpg", TargetExt("https://example.com/image.HEIC?dl=1"))
	assert.Equal(t, ".webp", TargetExt("https://example.com/image.webp?dl=1"))
	assert.Equal(t, ".png", TargetExt("content/image.png"))
	assert.Empty(t, TargetExt("https://example.com/image"))
}
