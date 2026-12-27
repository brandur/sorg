package imageresize

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
)

// EXIF tags that are handled specially.
const (
	exifTagOrientation     = 0x0112
	exifTagSubIFDs         = 0x014a
	exifTagExifIFD         = 0x8769
	exifTagGPSIFD          = 0x8825
	exifTagMakerNote       = 0x927c
	exifTagInteropIFD      = 0xa005
	exifTagBodySerial      = 0xa431
	exifTagLensSerial      = 0xa435
	exifTagPrintIM         = 0xc4a5
	exifTagCameraSerial    = 0xc62f
	exifTagMicrosoftFiller = 0xea1c
)

// exifDroppedTags are left out of published photos. They're either serial
// numbers, or large and of no use to anyone looking at a photo. SubIFDs are
// for previews. Orientation is because photos have already been turned upright,
// but it isn't always reset for ones that were HEIC.
var exifDroppedTags = []uint16{
	exifTagOrientation,
	exifTagSubIFDs,
	exifTagMakerNote,
	exifTagBodySerial,
	exifTagLensSerial,
	exifTagPrintIM,
	exifTagCameraSerial,
	exifTagMicrosoftFiller,
}

// exifTypeSizes are the sizes in bytes of a value of each EXIF type.
var exifTypeSizes = []int64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}

// Markers of JPEG segments.
const (
	jpegMarkerAPP1 = 0xe1
	jpegMarkerSOS  = 0xda // start of the image itself
)

var errBadEXIF = errors.New("bad EXIF")

var (
	exifPrefix   = []byte("Exif\x00\x00")
	webpEXIFType = []byte("EXIF")
)

// trimEXIFFile removes the bulk of the EXIF metadata from a JPEG or WebP file,
// but keeps what's interesting about how a photo was taken, like its camera,
// lens, and exposure.
//
// That's about 1 kB, but cameras add tens more: "maker notes" in a private
// format, a thumbnail, and padding. ImageMagick and MozJPEG copy all of it to
// every size of a photo.
func trimEXIFFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("error reading image: %w", err)
	}

	trimmed := trimEXIFImage(data)
	if bytes.Equal(trimmed, data) {
		return nil
	}

	if err := os.WriteFile(path, trimmed, 0o644); err != nil { //nolint:gosec // published
		return fmt.Errorf("error writing image: %w", err)
	}
	return nil
}

// trimEXIFImage is trimEXIFFile for an image's data. Anything that it doesn't
// understand is left as it is.
func trimEXIFImage(data []byte) []byte {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8}):
		return trimEXIFJPEG(data)
	case isWebP(data):
		return trimEXIFWebP(data)
	}
	return data
}

func isWebP(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

func trimEXIFJPEG(data []byte) []byte {
	out := slices.Clone(data[:2])
	pos := 2
	for pos+4 <= len(data) && data[pos] == 0xff && data[pos+1] != jpegMarkerSOS {
		end := pos + 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
		if end < pos+4 || end > len(data) {
			break
		}
		segment := data[pos:end]
		pos = end

		if tiff, ok := bytes.CutPrefix(segment[4:], exifPrefix); ok && segment[1] == jpegMarkerAPP1 {
			if trimmed, err := trimEXIF(tiff); err == nil && len(trimmed) < len(tiff) {
				out = append(out, 0xff, jpegMarkerAPP1)
				out = binary.BigEndian.AppendUint16(out, uint16(2+len(exifPrefix)+len(trimmed))) //nolint:gosec // smaller than it was
				out = append(out, exifPrefix...)
				out = append(out, trimmed...)
				continue
			}
		}
		out = append(out, segment...)
	}
	return append(out, data[pos:]...)
}

// findEXIF returns the EXIF data of a JPEG or WebP, starting with the prefix
// that it has in JPEGs, or nil if it has none.
func findEXIF(data []byte) []byte {
	if isWebP(data) {
		for pos := 12; pos+8 <= len(data); {
			size := int(binary.LittleEndian.Uint32(data[pos+4:]))
			if pos+8+size > len(data) {
				break
			}
			if bytes.HasPrefix(data[pos:], webpEXIFType) {
				return append(slices.Clone(exifPrefix), bytes.TrimPrefix(data[pos+8:pos+8+size], exifPrefix)...)
			}
			pos += 8 + size + size%2 // padded to an even size
		}
		return nil
	}

	for pos := 2; pos+4 <= len(data) && data[pos] == 0xff && data[pos+1] != jpegMarkerSOS; {
		end := pos + 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
		if end < pos+4 || end > len(data) {
			break
		}
		if data[pos+1] == jpegMarkerAPP1 && bytes.HasPrefix(data[pos+4:end], exifPrefix) {
			return data[pos+4 : end]
		}
		pos = end
	}
	return nil
}

func trimEXIFWebP(data []byte) []byte {
	out := slices.Clone(data[:12])
	pos := 12
	for pos+8 <= len(data) {
		var (
			size = int(binary.LittleEndian.Uint32(data[pos+4:]))
			end  = pos + 8 + size + size%2 // padded to an even size
		)
		if end > len(data) {
			break
		}
		chunk := data[pos:end]
		pos = end

		if bytes.HasPrefix(chunk, webpEXIFType) {
			// It should start with the TIFF header, but ImageMagick can leave
			// some or all of JPEG's prefix before it.
			tiff := bytes.TrimLeft(bytes.TrimPrefix(chunk[8:8+size], exifPrefix), "\x00")
			if trimmed, err := trimEXIF(tiff); err == nil && len(trimmed) < size {
				out = append(out, webpEXIFType...)
				out = binary.LittleEndian.AppendUint32(out, uint32(len(trimmed))) //nolint:gosec // smaller than it was
				out = append(out, trimmed...)
				if len(trimmed)%2 != 0 {
					out = append(out, 0)
				}
				continue
			}
		}
		out = append(out, chunk...)
	}
	out = append(out, data[pos:]...)

	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8)) //nolint:gosec // no larger than it was
	return out
}

// exifEntry is a tag and its value, which is another directory of them if
// children isn't nil.
type exifEntry struct {
	tag, typ uint16
	count    uint32
	value    []byte
	children []*exifEntry
}

// trimEXIF rebuilds EXIF data, which has the format of a TIFF file, with only
// the tags that are worth keeping. The thumbnail isn't one of them: it's in a
// second directory that the first links to.
func trimEXIF(tiff []byte) ([]byte, error) {
	if len(tiff) < 8 {
		return nil, errBadEXIF
	}

	var order interface {
		binary.ByteOrder
		binary.AppendByteOrder
	}
	switch string(tiff[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return nil, errBadEXIF
	}

	entries, err := readEXIFDirectory(tiff, order, order.Uint32(tiff[4:]), exifTagExifIFD, exifTagGPSIFD)
	if err != nil {
		return nil, err
	}

	out := order.AppendUint32(slices.Clone(tiff[:4]), 8)
	return appendEXIFDirectory(out, order, entries), nil
}

// readEXIFDirectory reads the directory at offset. childTags are those whose
// value is the offset of another one.
func readEXIFDirectory(tiff []byte, order binary.ByteOrder, offset uint32, childTags ...uint16) ([]*exifEntry, error) {
	start := int64(offset)
	if start+2 > int64(len(tiff)) {
		return nil, errBadEXIF
	}
	count := int64(order.Uint16(tiff[start:]))
	if start+2+count*12 > int64(len(tiff)) {
		return nil, errBadEXIF
	}

	entries := []*exifEntry{}
	for i := range count {
		data := tiff[start+2+i*12:][:12]
		entry := &exifEntry{tag: order.Uint16(data), typ: order.Uint16(data[2:]), count: order.Uint32(data[4:])}

		if slices.Contains(exifDroppedTags, entry.tag) {
			continue
		}

		if slices.Contains(childTags, entry.tag) {
			var err error
			entry.children, err = readEXIFDirectory(tiff, order, order.Uint32(data[8:]), exifTagInteropIFD)
			if err != nil {
				return nil, err
			}
			entries = append(entries, entry)
			continue
		}

		// Nothing can read a value of an unknown type or that's out of bounds,
		// so those are dropped too.
		if int(entry.typ) >= len(exifTypeSizes) || entry.typ == 0 {
			continue
		}
		size := int64(entry.count) * exifTypeSizes[entry.typ]
		if size <= 4 {
			entry.value = data[8:12]
		} else {
			valueStart := int64(order.Uint32(data[8:]))
			if valueStart+size > int64(len(tiff)) {
				continue
			}
			entry.value = tiff[valueStart : valueStart+size]
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// appendEXIFDirectory appends a directory to out, followed by the values that
// don't fit in it.
func appendEXIFDirectory(out []byte, order interface {
	binary.ByteOrder
	binary.AppendByteOrder
}, entries []*exifEntry,
) []byte {
	out = order.AppendUint16(out, uint16(min(len(entries), math.MaxUint16)))
	table := len(out)
	out = append(out, make([]byte, len(entries)*12+4)...) // ends in no next directory

	for i, entry := range entries {
		var (
			position = table + i*12
			offset   = uint32(len(out)) //nolint:gosec // smaller than it was
		)
		order.PutUint16(out[position:], entry.tag)
		order.PutUint16(out[position+2:], entry.typ)
		order.PutUint32(out[position+4:], entry.count)

		switch {
		case entry.children != nil:
			order.PutUint32(out[position+8:], offset)
			out = appendEXIFDirectory(out, order, entry.children)
		case len(entry.value) <= 4:
			copy(out[position+8:], entry.value)
		default:
			order.PutUint32(out[position+8:], offset)
			out = append(out, entry.value...)
			if len(entry.value)%2 != 0 { // values start at even offsets
				out = append(out, 0)
			}
		}
	}
	return out
}
