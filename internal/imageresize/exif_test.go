package imageresize

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	exifTypeASCII     = 2
	exifTypeLong      = 4
	exifTypeRational  = 5
	exifTypeUndefined = 7
)

func exifString(tag uint16, s string) *exifEntry {
	return &exifEntry{tag: tag, typ: exifTypeASCII, count: uint32(len(s) + 1), value: append([]byte(s), 0)} //nolint:gosec // small
}

// testEXIF returns EXIF data like a camera's.
func testEXIF(order interface {
	binary.ByteOrder
	binary.AppendByteOrder
},
) []byte {
	header := []byte("II*\x00")
	if order.String() == binary.BigEndian.String() {
		header = []byte("MM\x00*")
	}

	junk := bytes.Repeat([]byte("junk"), 5000)
	tiff := appendEXIFDirectory(order.AppendUint32(header, 8), order, []*exifEntry{
		exifString(0x0110, "Canon EOS R6"),
		exifString(exifTagOrientation, "upside down"),
		{tag: exifTagExifIFD, typ: exifTypeLong, count: 1, children: []*exifEntry{
			{tag: 0x829a, typ: exifTypeRational, count: 1, value: []byte("exposure")},
			{tag: exifTagMakerNote, typ: exifTypeUndefined, count: uint32(len(junk)), value: junk}, //nolint:gosec // small
			{tag: exifTagInteropIFD, typ: exifTypeLong, count: 1, children: []*exifEntry{exifString(0x0001, "R98")}},
			exifString(exifTagBodySerial, "123456789"),
			exifString(0xa434, "RF24-105mm F4 L IS USM"),
			exifString(exifTagLensSerial, "987654321"),
		}},
		exifString(exifTagCameraSerial, "123456789"),
	})

	// Link to a second directory, for a thumbnail.
	order.PutUint32(tiff[8+2+4*12:], uint32(len(tiff))) //nolint:gosec // small
	return append(appendEXIFDirectory(tiff, order, []*exifEntry{exifString(0x0103, "thumbnail")}), junk...)
}

func requireTrimmedEXIF(t *testing.T, data []byte) {
	t.Helper()

	for _, kept := range []string{"Canon EOS R6\x00", "exposure", "R98\x00", "RF24-105mm F4 L IS USM\x00"} {
		require.Contains(t, string(data), kept)
	}
	for _, dropped := range []string{"junk", "123456789", "987654321", "thumbnail", "upside down"} {
		require.NotContains(t, string(data), dropped)
	}
}

func TestTrimEXIF(t *testing.T) {
	t.Parallel()

	t.Run("LittleEndian", func(t *testing.T) {
		t.Parallel()

		trimmed, err := trimEXIF(testEXIF(binary.LittleEndian))
		require.NoError(t, err)
		require.Less(t, len(trimmed), 300)
		requireTrimmedEXIF(t, trimmed)

		again, err := trimEXIF(trimmed)
		require.NoError(t, err)
		require.Equal(t, trimmed, again)
	})

	t.Run("BigEndian", func(t *testing.T) {
		t.Parallel()

		trimmed, err := trimEXIF(testEXIF(binary.BigEndian))
		require.NoError(t, err)
		requireTrimmedEXIF(t, trimmed)
	})

	t.Run("Truncated", func(t *testing.T) {
		t.Parallel()

		// It doesn't matter what's returned, but it mustn't panic.
		full := testEXIF(binary.LittleEndian)
		for size := range 600 {
			_, _ = trimEXIF(full[:size])
		}
	})
}

func TestTrimEXIFImage(t *testing.T) {
	t.Parallel()

	exif := testEXIF(binary.LittleEndian)

	t.Run("JPEG", func(t *testing.T) {
		t.Parallel()

		var plain bytes.Buffer
		require.NoError(t, jpeg.Encode(&plain, image.NewGray(image.Rect(0, 0, 8, 8)), nil))
		require.Equal(t, plain.Bytes(), trimEXIFImage(plain.Bytes()))

		withEXIF := append([]byte{0xff, 0xd8, 0xff, 0xe1}, 0, 0)
		binary.BigEndian.PutUint16(withEXIF[4:], uint16(2+len(exifPrefix)+len(exif))) //nolint:gosec // small
		withEXIF = append(append(append(withEXIF, exifPrefix...), exif...), plain.Bytes()[2:]...)

		trimmed := trimEXIFImage(withEXIF)
		requireTrimmedEXIF(t, trimmed)
		require.True(t, bytes.HasSuffix(trimmed, plain.Bytes()[2:]))
		_, err := jpeg.Decode(bytes.NewReader(trimmed))
		require.NoError(t, err)
	})

	t.Run("WebP", func(t *testing.T) {
		t.Parallel()

		// ImageMagick can leave part of JPEG's prefix.
		for _, prefix := range []string{"", "\x00\x00", "Exif\x00\x00"} {
			var (
				value = append([]byte(prefix), exif...)
				webp  = []byte("RIFF\x00\x00\x00\x00WEBPVP8 \x02\x00\x00\x00okEXIF")
			)
			webp = append(binary.LittleEndian.AppendUint32(webp, uint32(len(value))), value...) //nolint:gosec // small
			webp = append(webp, "XMP \x02\x00\x00\x00ok"...)
			binary.LittleEndian.PutUint32(webp[4:], uint32(len(webp)-8)) //nolint:gosec // small

			trimmed := trimEXIFImage(webp)
			requireTrimmedEXIF(t, trimmed)
			require.Equal(t, "EXIF", string(trimmed[22:26]))
			require.Equal(t, "II*\x00", string(trimmed[30:34]))
			require.True(t, bytes.HasSuffix(trimmed, []byte("XMP \x02\x00\x00\x00ok")))
			require.Equal(t, len(trimmed)-8, int(binary.LittleEndian.Uint32(trimmed[4:])))
		}
	})

	t.Run("Other", func(t *testing.T) {
		t.Parallel()

		require.Equal(t, []byte("\x89PNG"), trimEXIFImage([]byte("\x89PNG")))
		require.Empty(t, trimEXIFImage(nil))
	})
}
