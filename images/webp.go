package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"

	"github.com/deepteams/webp"
)

// A 50 megapixel photo takes about 300 MB of memory while it's being resized.
const maxPixels = 50_000_000

// WebP makes WebP images from JPEG, PNG and WebP.
type WebP struct{}

func (WebP) Type() string { return "image/webp" }

// Resize turns photos the right way up. It keeps their colour profile, and
// leaves out other hidden details such as where they were taken.
func (WebP) Resize(source []byte, job Job) (Result, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(source))
	if errors.Is(err, image.ErrFormat) {
		return Result{}, ErrUnsupported
	}
	if err != nil {
		return Result{}, fmt.Errorf("images: read size: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return Result{}, ErrUnsupported
	}
	if config.Width > maxPixels/config.Height {
		return Result{}, ErrTooLarge
	}
	if format == "webp" {
		if f, err := webp.GetFeatures(bytes.NewReader(source)); err != nil || f.HasAnimation {
			return Result{}, ErrUnsupported
		}
	}
	src, _, err := image.Decode(bytes.NewReader(source))
	if err != nil {
		return Result{}, fmt.Errorf("images: decode: %w", err)
	}

	hidden := readMetadata(source, format)
	turn := hidden.orientation
	w, h := turn.size(config.Width, config.Height)
	areaW, areaH := job.Preset.area(w, h)
	outW, outH := job.Preset.Size(w, h, job.Width)

	// Crop as CSS does with object-position, and in the source's own direction.
	x := int(math.Round(float64(w-areaW) * job.FocusX))
	y := int(math.Round(float64(h-areaH) * job.FocusY))
	a := turn.source(x, y, config.Width, config.Height)
	b := turn.source(x+areaW-1, y+areaH-1, config.Width, config.Height)
	area := image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X)+1, max(a.Y, b.Y)+1)
	smallW, smallH := turn.size(outW, outH)
	out := turn.apply(resize(src, area.Add(src.Bounds().Min), smallW, smallH))

	quality := job.Preset.Quality
	if quality == 0 {
		quality = 78
	}
	options := webp.DefaultOptions()
	options.Quality = float32(quality)
	var data bytes.Buffer
	if err := webp.Encode(&data, out, options); err != nil {
		return Result{}, fmt.Errorf("images: encode: %w", err)
	}
	made := data.Bytes()
	if hidden.profile != nil {
		made = withProfile(made, hidden.profile, outW, outH)
	}
	return Result{Data: made, SourceWidth: w, SourceHeight: h}, nil
}

// withProfile adds a colour profile to a WebP file, which is a list of chunks. An
// extended header comes first, and the profile goes right after it.
func withProfile(data, profile []byte, w, h int) []byte {
	const hasProfile = 0x20
	chunks := data[12:]
	header := make([]byte, 10)
	if string(chunks[:4]) == "VP8X" {
		copy(header, chunks[8:18])
		chunks = chunks[18:]
	} else {
		put24 := func(b []byte, v int) { b[0], b[1], b[2] = byte(v), byte(v>>8), byte(v>>16) }
		put24(header[4:], w-1)
		put24(header[7:], h-1)
	}
	header[0] |= hasProfile
	out := []byte("RIFF\x00\x00\x00\x00WEBP")
	add := func(name string, b []byte) {
		out = binary.LittleEndian.AppendUint32(append(out, name...), uint32(len(b)))
		out = append(out, b...)
		if len(b)%2 == 1 {
			out = append(out, 0)
		}
	}
	add("VP8X", header)
	add("ICCP", profile)
	out = append(out, chunks...)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

// Size returns the size of an image as it is shown, which for a photo can
// differ from how it is stored.
func Size(source []byte) (w, h int, ok bool) {
	config, format, err := image.DecodeConfig(bytes.NewReader(source))
	if err != nil {
		return 0, 0, false
	}
	w, h = readMetadata(source, format).orientation.size(config.Width, config.Height)
	return w, h, true
}

// span is the run of source pixels that make up one pixel, with their weights.
type span struct {
	start   int
	weights []float32
}

func spans(from, to int) []span {
	scale := float64(from) / float64(to)
	stretch := max(scale, 1)
	out := make([]span, to)
	for i := range out {
		center := (float64(i)+0.5)*scale - 0.5
		first := max(0, int(math.Ceil(center-2*stretch)))
		last := min(from-1, int(math.Floor(center+2*stretch)))
		weights, sum := make([]float32, last-first+1), 0.0
		for j := range weights {
			v := catmullRom(math.Abs(float64(first+j)-center) / stretch)
			weights[j] = float32(v)
			sum += v
		}
		for j := range weights {
			weights[j] /= float32(sum)
		}
		out[i] = span{first, weights}
	}
	return out
}

func catmullRom(t float64) float64 {
	switch {
	case t < 1:
		return (1.5*t-2.5)*t*t + 1
	case t < 2:
		return ((-0.5*t+2.5)*t-4)*t + 2
	}
	return 0
}

// resize scales an area of src. It reads a row at a time, since scaling a large
// photo in one go takes several times the memory of the photo itself.
func resize(src image.Image, area image.Rectangle, w, h int) *image.NRGBA {
	columns, lines := spans(area.Dx(), w), spans(area.Dy(), h)
	most := 0
	for _, line := range lines {
		most = max(most, len(line.weights))
	}
	rows := make([][]float32, most) // those in use, each at its number modulo most
	for i := range rows {
		rows[i] = make([]float32, w*4)
	}
	strip := image.NewRGBA(image.Rect(0, 0, area.Dx(), 1))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sum := make([]float32, w*4)
	next := 0
	for y, line := range lines {
		for next = max(next, line.start); next < line.start+len(line.weights); next++ {
			draw.Draw(strip, strip.Bounds(), src, image.Pt(area.Min.X, area.Min.Y+next), draw.Src)
			row := rows[next%most]
			for x, column := range columns {
				var r, g, b, a float32
				pixels := strip.Pix[column.start*4:]
				for i, weight := range column.weights {
					p := pixels[i*4 : i*4+4 : i*4+4]
					r += float32(p[0]) * weight
					g += float32(p[1]) * weight
					b += float32(p[2]) * weight
					a += float32(p[3]) * weight
				}
				to := row[x*4 : x*4+4 : x*4+4]
				to[0], to[1], to[2], to[3] = r, g, b, a
			}
		}
		clear(sum)
		for i, weight := range line.weights {
			for x, v := range rows[(line.start+i)%most] {
				sum[x] += v * weight
			}
		}
		to := out.Pix[y*out.Stride:]
		for x := 0; x < len(sum); x += 4 {
			alpha := min(255, sum[x+3])
			if alpha < 0.5 {
				continue
			}
			// The rows are multiplied by alpha, and the result isn't.
			for c := range 3 {
				to[x+c] = uint8(min(255, max(0, sum[x+c]*255/alpha)) + 0.5)
			}
			to[x+3] = uint8(alpha + 0.5)
		}
	}
	return out
}
