package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"slices"
	"testing"

	"github.com/deepteams/webp"
)

var (
	red, green  = color.NRGBA{220, 20, 20, 255}, color.NRGBA{20, 200, 20, 255}
	blue, white = color.NRGBA{20, 20, 220, 255}, color.NRGBA{240, 240, 240, 255}
)

// quarters has red and green at the top, and blue and white at the bottom.
func quarters(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, c := range []color.Color{red, green, blue, white} {
		x, y := i%2*w/2, i/2*h/2
		draw.Draw(m, image.Rect(x, y, x+w/2, y+h/2), image.NewUniform(c), image.Point{}, draw.Src)
	}
	return m
}

func asPNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// asJPEG adds segments after the start of the file, as cameras do.
func asJPEG(t *testing.T, m image.Image, segments ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	out := slices.Clone(b.Bytes()[:2])
	for _, s := range segments {
		out = append(out, 0xFF, s[0])
		out = binary.BigEndian.AppendUint16(out, uint16(len(s)+1))
		out = append(out, s[1:]...)
	}
	return append(out, b.Bytes()[2:]...)
}

func exif(orientation uint16) []byte {
	b := append([]byte{0xE1}, "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01"...)
	b = binary.BigEndian.AppendUint16(b, orientation)
	return append(b, 0, 0, 0, 0, 0, 0)
}

func make1(t *testing.T, source []byte, job Job) (image.Image, Result) {
	t.Helper()
	result, err := WebP{}.Resize(source, job)
	if err != nil {
		t.Fatal(err)
	}
	m, err := webp.Decode(bytes.NewReader(result.Data))
	if err != nil {
		t.Fatal(err)
	}
	return m, result
}

func near(c color.Color, want color.NRGBA) bool {
	got := color.NRGBAModel.Convert(c).(color.NRGBA)
	off := func(a, b uint8) bool { return math.Abs(float64(a)-float64(b)) > 25 }
	return !off(got.R, want.R) && !off(got.G, want.G) && !off(got.B, want.B) && !off(got.A, want.A)
}

func TestPhotosAreTurnedTheRightWayUp(t *testing.T) {
	shown := quarters(160, 80)
	for o := orientation(1); o <= 8; o++ {
		// Store the image as a camera held that way would.
		w, h := o.size(160, 80)
		stored := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range 80 {
			for x := range 160 {
				at := o.source(x, y, w, h)
				stored.Set(at.X, at.Y, shown.At(x, y))
			}
		}
		source := asJPEG(t, stored, exif(uint16(o)))
		if w, h, ok := Size(source); !ok || w != 160 || h != 80 {
			t.Errorf("orientation %d: size %d x %d", o, w, h)
		}
		m, result := make1(t, source, Job{Preset: Preset{Width: 80}})
		if m.Bounds().Dx() != 80 || m.Bounds().Dy() != 40 || result.SourceWidth != 160 {
			t.Errorf("orientation %d: made %v from %d", o, m.Bounds(), result.SourceWidth)
		}
		for i, c := range []color.NRGBA{red, green, blue, white} {
			if got := m.At(20+i%2*40, 10+i/2*20); !near(got, c) {
				t.Errorf("orientation %d: corner %d is %v", o, i, got)
			}
		}
		// The focal point is where it is in the image as it's shown.
		m, _ = make1(t, source, Job{Preset: Preset{Width: 20, Height: 20, Fit: Crop}, FocusX: 1, FocusY: 0})
		if got := m.At(15, 4); !near(got, green) {
			t.Errorf("orientation %d: cropped to %v", o, got)
		}
	}
}

func TestOrientationsMatchExif(t *testing.T) {
	// Where Exif says that the stored top left corner is shown.
	for o, want := range map[orientation]image.Point{1: {0, 0}, 2: {1, 0}, 3: {1, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 1}, 8: {0, 1}} {
		for x := range 2 {
			for y := range 2 {
				if (o.source(x, y, 2, 2) == image.Point{}) != (image.Pt(x, y) == want) {
					t.Errorf("orientation %d shows %v at %d,%d", o, o.source(x, y, 2, 2), x, y)
				}
			}
		}
	}
}

func TestTransparencyAndProfileAreKept(t *testing.T) {
	m := quarters(200, 200)
	draw.Draw(m, image.Rect(0, 0, 100, 100), image.Transparent, image.Point{}, draw.Src)
	out, _ := make1(t, asPNG(t, m), Job{Preset: Preset{Width: 100}})
	if _, _, _, a := out.At(20, 20).RGBA(); a != 0 {
		t.Errorf("alpha is %d", a)
	}
	if !near(out.At(75, 25), green) {
		t.Errorf("green became %v", out.At(75, 25))
	}

	profile := make([]byte, 201)
	copy(profile[16:], "RGB ")
	part := append([]byte{0xE2}, "ICC_PROFILE\x00\x01\x01"...)
	out, result := make1(t, asJPEG(t, quarters(200, 100), exif(1), append(part, profile...)), Job{Preset: Preset{Width: 100}})
	if !near(out.At(20, 10), red) || out.Bounds().Dx() != 100 {
		t.Errorf("with a profile: %v, %v", out.Bounds(), out.At(20, 10))
	}
	if !bytes.Contains(result.Data, profile) || bytes.Contains(result.Data, []byte("Exif")) {
		t.Error("the profile is missing, or the hidden details aren't")
	}
	var see bytes.Buffer
	if err := webp.Encode(&see, m, nil); err != nil {
		t.Fatal(err)
	}
	both, err := webp.Decode(bytes.NewReader(withProfile(see.Bytes(), profile, 200, 200)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := both.At(40, 40).RGBA(); a != 0 || !near(both.At(150, 50), green) {
		t.Error("the profile changed a transparent image")
	}
	// WebP files keep theirs when they are the source.
	if _, again := make1(t, result.Data, Job{Preset: Preset{Width: 50}}); !bytes.Contains(again.Data, profile) {
		t.Error("the profile of a WebP is lost")
	}
}

func TestSizes(t *testing.T) {
	tests := []struct {
		preset Preset
		w, h   int
		size   [2]int
		widths []int
	}{
		{Preset{Width: 600}, 4000, 2000, [2]int{600, 300}, []int{320, 960, 1200}},
		{Preset{Width: 600}, 1000, 500, [2]int{600, 300}, []int{320, 960}},
		{Preset{Width: 600}, 400, 200, [2]int{400, 200}, []int{320}},
		{Preset{Height: 300}, 4000, 2000, [2]int{600, 300}, []int{320, 960}},
		{Preset{Width: 600, Height: 100}, 4000, 2000, [2]int{200, 100}, []int{320}},
		{Preset{Width: 600, Height: 400, Fit: Crop}, 4000, 4000, [2]int{600, 400}, []int{320, 960, 1200}},
		{Preset{Width: 600, Height: 400, Fit: Crop}, 300, 300, [2]int{300, 200}, []int{}},
	}
	for _, test := range tests {
		w, h := test.preset.Size(test.w, test.h, 0)
		widths := test.preset.Widths(test.w, test.h)
		if [2]int{w, h} != test.size || !slices.Equal(widths, test.widths) {
			t.Errorf("%+v of %dx%d: %dx%d and %v", test.preset, test.w, test.h, w, h, widths)
		}
		for _, width := range widths {
			if got, _ := test.preset.Size(test.w, test.h, width); got != width || !test.preset.Allows(width) {
				t.Errorf("%+v offers %d and gives %d", test.preset, width, got)
			}
		}
	}
	if (Preset{Width: 600}).Allows(601) {
		t.Error("any width is allowed")
	}
}

func TestWhatCannotBeResized(t *testing.T) {
	if _, err := (WebP{}).Resize([]byte("<svg/>"), Job{Preset: Preset{Width: 1}}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("text: %v", err)
	}
	// Only the header says that it is huge.
	huge := asPNG(t, quarters(2, 2))
	binary.BigEndian.PutUint32(huge[16:], 60_000)
	binary.BigEndian.PutUint32(huge[20:], 60_000)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	if _, err := (WebP{}).Resize(huge, Job{Preset: Preset{Width: 1}}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge: %v", err)
	}
	// Broken details are no reason to fail, or worse.
	good := asJPEG(t, quarters(40, 40), exif(6))
	for i := range min(len(good), 120) {
		readMetadata(good[:i], "jpeg")
		broken := slices.Clone(good)
		broken[i] = 0xFF
		_, _ = WebP{}.Resize(broken, Job{Preset: Preset{Width: 10}})
	}
	for name, preset := range map[string]Preset{"a b": {Width: 1}, "none": {}, "crop": {Width: 5, Fit: Crop}, "fit": {Width: 5, Fit: "x"}, "big": {Width: 9999}, "q": {Width: 5, Quality: 101}} {
		if (Presets{name: preset}).Check() == nil {
			t.Errorf("%s: %+v is accepted", name, preset)
		}
	}
}

func chunk(name string, data []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	out = append(append(out, name...), data...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[4:]))
}

func TestOddPNGFiles(t *testing.T) {
	plain := asPNG(t, quarters(80, 160))
	if w, _, _ := Size(append(slices.Clone(plain), chunk("eXIf", exif(6)[7:])...)); w != 80 {
		t.Error("data after the end of the image turns it")
	}

	// A small chunk can hold a large profile, so only one is unpacked.
	profile := func(last byte) []byte {
		raw := make([]byte, 1<<20)
		copy(raw[16:], "RGB ")
		raw[len(raw)-1] = last
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		_, _ = w.Write(raw)
		_ = w.Close()
		return chunk("iCCP", append([]byte("p\x00\x00"), b.Bytes()...))
	}
	many := slices.Concat(plain[:33], profile(1), profile(2), plain[33:])
	if got := readMetadata(many, "png").profile; len(got) != 1<<20 || got[len(got)-1] != 1 {
		t.Error("the first profile isn't the one that is used")
	}
	invalid := slices.Concat(plain[:33], chunk("iCCP", []byte("p")), profile(2), plain[33:])
	if readMetadata(invalid, "png").profile != nil {
		t.Error("another profile is unpacked after an invalid one")
	}
}

func TestOrientationInPNGAndWebP(t *testing.T) {
	// Stored on its side, as orientation 6 says.
	stored := quarters(80, 160)
	tiff := exif(6)[7:]
	plain := asPNG(t, stored)
	end := len(plain) - 12 // IEND
	sources := map[string][]byte{
		"PNG before its pixels": slices.Concat(plain[:33], chunk("eXIf", tiff), plain[33:]),
		"PNG after its pixels":  slices.Concat(plain[:end], chunk("eXIf", tiff), plain[end:]),
	}
	var b bytes.Buffer
	if err := webp.Encode(&b, stored, nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"WebP": tiff, "WebP with a prefix": append([]byte("Exif\x00\x00"), tiff...)} {
		profile := make([]byte, 200)
		copy(profile[16:], "RGB ")
		file := withProfile(b.Bytes(), profile, 80, 160)
		file[20] |= 0x08 // it has Exif
		file = binary.LittleEndian.AppendUint32(append(file, "EXIF"...), uint32(len(data)))
		file = append(file, data...)
		binary.LittleEndian.PutUint32(file[4:], uint32(len(file)-8))
		sources[name] = file
	}
	for name, source := range sources {
		if w, h, _ := Size(source); w != 160 || h != 80 {
			t.Errorf("%s: %d x %d", name, w, h)
		}
		m, _ := make1(t, source, Job{Preset: Preset{Width: 80}})
		// Turned to the right, the bottom left corner comes first.
		if !near(m.At(10, 10), blue) || !near(m.At(70, 10), red) {
			t.Errorf("%s: %v, %v", name, m.At(10, 10), m.At(70, 10))
		}
	}
}

func TestProfilePartsAreJoinedInOrder(t *testing.T) {
	profile := make([]byte, 300)
	copy(profile[16:], "RGB ")
	profile[299] = 7
	part := func(number, count byte, data []byte) []byte {
		return append(append([]byte{0xE2}, "ICC_PROFILE\x00"...), append([]byte{number, count}, data...)...)
	}
	m := quarters(20, 20)
	if got := readMetadata(asJPEG(t, m, part(2, 2, profile[150:]), part(1, 2, profile[:150])), "jpeg").profile; !bytes.Equal(got, profile) {
		t.Error("the parts are joined in the wrong order")
	}
	for name, parts := range map[string][][]byte{
		"missing":          {part(1, 2, profile)},
		"different counts": {part(1, 3, profile[:150]), part(2, 2, profile[150:])},
		"twice":            {part(1, 2, profile[:150]), part(2, 2, profile[150:]), part(2, 2, profile[150:])},
		"above the count":  {part(1, 1, profile), part(2, 1, profile)},
		"zero":             {part(0, 1, profile), part(1, 1, profile)},
	} {
		if readMetadata(asJPEG(t, m, parts...), "jpeg").profile != nil {
			t.Errorf("a profile with wrong parts is used: %s", name)
		}
	}
}
