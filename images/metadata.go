package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"io"

	"github.com/deepteams/webp/mux"
)

// orientation is how a camera was held, as Exif numbers it from 1 to 8. Zero
// means that the image doesn't say.
type orientation int

// size turns a stored size into the shown one, and back.
func (o orientation) size(w, h int) (int, int) {
	if o >= 5 {
		return h, w
	}
	return w, h
}

// source returns where a shown pixel is in a stored image of w by h.
func (o orientation) source(x, y, w, h int) image.Point {
	switch o {
	case 2:
		return image.Pt(w-1-x, y)
	case 3:
		return image.Pt(w-1-x, h-1-y)
	case 4:
		return image.Pt(x, h-1-y)
	case 5:
		return image.Pt(y, x)
	case 6:
		return image.Pt(y, h-1-x)
	case 7:
		return image.Pt(w-1-y, h-1-x)
	case 8:
		return image.Pt(w-1-y, x)
	}
	return image.Pt(x, y)
}

// apply turns an image the right way up.
func (o orientation) apply(src *image.NRGBA) *image.NRGBA {
	if o < 2 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	outW, outH := o.size(w, h)
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for y := range outH {
		for x := range outW {
			from := o.source(x, y, w, h)
			copy(out.Pix[out.PixOffset(x, y):][:4], src.Pix[src.PixOffset(from.X, from.Y):][:4])
		}
	}
	return out
}

type metadata struct {
	orientation orientation
	profile     []byte // the ICC colour profile, if it is for RGB
}

func readMetadata(source []byte, format string) metadata {
	var m metadata
	switch format {
	case "jpeg":
		m = jpegMetadata(source)
	case "png":
		m = pngMetadata(source)
	case "webp":
		if d, err := mux.NewDemuxer(source); err == nil {
			m.profile, _ = d.GetChunk(mux.FourCCICCP)
			exif, _ := d.GetChunk(mux.FourCCEXIF)
			// Some programs keep the prefix that JPEG needs.
			m.orientation = exifOrientation(bytes.TrimPrefix(exif, []byte("Exif\x00\x00")))
		}
	}
	// A profile for print or greyscale doesn't fit what is made here.
	if len(m.profile) < 128 || string(m.profile[16:20]) != "RGB " {
		m.profile = nil
	}
	return m
}

func jpegMetadata(b []byte) metadata {
	var m metadata
	// Large profiles are split, with the number and count of each part first.
	// The parts can be in any order. If they don't add up, none are used.
	parts, count, broken := map[byte][]byte{}, byte(0), false
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		marker := b[i+1]
		if marker == 0xFF { // padding
			i++
			continue
		}
		length := int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xDA || length < 2 || i+2+length > len(b) {
			break
		}
		segment := b[i+4 : i+2+length]
		if exif, ok := bytes.CutPrefix(segment, []byte("Exif\x00\x00")); ok && marker == 0xE1 && m.orientation == 0 {
			m.orientation = exifOrientation(exif)
		}
		if part, ok := bytes.CutPrefix(segment, []byte("ICC_PROFILE\x00")); ok && marker == 0xE2 && len(part) > 2 {
			n, of := part[0], part[1]
			if n == 0 || n > of || parts[n] != nil || count != 0 && of != count {
				broken = true
			}
			parts[n], count = part[2:], of
		}
		i += 2 + length
	}
	if !broken && len(parts) == int(count) {
		for n := range len(parts) {
			m.profile = append(m.profile, parts[byte(n+1)]...)
		}
	}
	return m
}

func exifOrientation(b []byte) orientation {
	if len(b) < 8 {
		return 0
	}
	var order binary.ByteOrder = binary.LittleEndian
	if string(b[:2]) == "MM" {
		order = binary.BigEndian
	}
	at := uint64(order.Uint32(b[4:]))
	if at+2 > uint64(len(b)) {
		return 0
	}
	count := int(order.Uint16(b[at:]))
	for entry := b[at+2:]; count > 0 && len(entry) >= 12; count-- {
		if order.Uint16(entry) == 0x0112 {
			if v := order.Uint16(entry[8:]); v >= 1 && v <= 8 {
				return orientation(v)
			}
			return 0
		}
		entry = entry[12:]
	}
	return 0
}

func pngMetadata(b []byte) metadata {
	var m metadata
	unpacked := false
	for i := 8; i+12 <= len(b); {
		length := uint64(binary.BigEndian.Uint32(b[i:]))
		if uint64(i)+12+length > uint64(len(b)) {
			break
		}
		data := b[i+8 : i+8+int(length)]
		switch string(b[i+4 : i+8]) {
		case "eXIf":
			m.orientation = exifOrientation(data)
		case "iCCP":
			// There can be one. Unpacking more would let a small file keep the
			// server busy.
			if !unpacked {
				m.profile, unpacked = pngProfile(data), true
			}
		case "IEND":
			return m
		}
		i += 12 + int(length)
	}
	return m
}

// pngProfile reads a name, a zero, the compression method and the profile.
func pngProfile(data []byte) []byte {
	name := bytes.IndexByte(data, 0)
	if name < 0 || name+2 > len(data) {
		return nil
	}
	r, err := zlib.NewReader(bytes.NewReader(data[name+2:]))
	if err != nil {
		return nil
	}
	profile, err := io.ReadAll(io.LimitReader(r, 4<<20))
	if err != nil {
		return nil
	}
	return profile
}
