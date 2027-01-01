// Package images makes smaller versions of images, in sizes that the
// application names.
package images

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
)

// Fit tells how an image fills a preset that has both a width and a height.
type Fit string

const (
	// Contain keeps the whole image, within the width and height. It is the default.
	Contain Fit = ""
	// Crop fills the width and height, and cuts off what falls outside. The
	// image's focal point decides which part is kept.
	Crop Fit = "crop"
)

// Preset is a size that templates can ask for. Images are never enlarged.
type Preset struct {
	// Width and Height are in pixels. Leave one out to follow the image's shape.
	Width, Height int
	Fit           Fit
	// Quality is from 1 to 100. The default is 78.
	Quality int
}

// Presets holds the sizes of a site by name.
type Presets map[string]Preset

const maxSide = 5000

var presetName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Check returns an error if a preset can't be used.
func (p Presets) Check() error {
	for name, preset := range p {
		problem := ""
		switch {
		case !presetName.MatchString(name):
			problem = "use letters, digits, underscores or hyphens for its name"
		case preset.Width < 0 || preset.Height < 0 || preset.Width > maxSide || preset.Height > maxSide:
			problem = fmt.Sprintf("its sides must be from 0 to %d pixels", maxSide)
		case preset.Width == 0 && preset.Height == 0:
			problem = "it needs a width or a height"
		case preset.Fit != Contain && preset.Fit != Crop:
			problem = fmt.Sprintf("there is no fit %q", preset.Fit)
		case preset.Fit == Crop && (preset.Width == 0 || preset.Height == 0):
			problem = "cropping needs both a width and a height"
		case preset.Quality < 0 || preset.Quality > 100:
			problem = "its quality must be from 1 to 100"
		}
		if problem != "" {
			return fmt.Errorf("image preset %q: %s", name, problem)
		}
	}
	return nil
}

// The widths that images are also made in, so that browsers can choose.
var steps = []int{320, 640, 960, 1280, 1920, 2560}

// Allows reports whether an image may be made in a width. Zero is the preset's
// own size. Only a few are allowed, so that visitors can't ask for endless work.
func (p Preset) Allows(width int) bool {
	return width == 0 || p.Width > 0 && width == 2*p.Width || slices.Contains(steps, width)
}

// area returns how much of a w by h image the preset shows.
func (p Preset) area(w, h int) (int, int) {
	if p.Fit != Crop {
		return w, h
	}
	scale := min(float64(w)/float64(p.Width), float64(h)/float64(p.Height))
	return within(float64(p.Width)*scale, w), within(float64(p.Height)*scale, h)
}

func within(v float64, most int) int { return min(most, max(1, int(math.Round(v)))) }

// Size returns the size that a w by h image gets. A width other than zero is
// one of those in Widths.
func (p Preset) Size(w, h, width int) (int, int) {
	aw, ah := p.area(w, h)
	scale := 1.0
	if width > 0 {
		scale = min(scale, float64(width)/float64(aw))
	} else {
		if p.Width > 0 {
			scale = min(scale, float64(p.Width)/float64(aw))
		}
		if p.Height > 0 {
			scale = min(scale, float64(p.Height)/float64(ah))
		}
	}
	return within(float64(aw)*scale, aw), within(float64(ah)*scale, ah)
}

// Widths returns the other widths worth offering for a w by h image: smaller ones
// for small screens, and up to twice the size for sharp ones.
func (p Preset) Widths(w, h int) []int {
	most, _ := p.area(w, h)
	own, _ := p.Size(w, h, 0)
	var out []int
	for _, step := range steps {
		near := step*5 > own*4 && step*4 < own*5
		if step <= most && step < 2*own && !near {
			out = append(out, step)
		}
	}
	if own == p.Width && 2*own <= most {
		out = append(out, 2*own)
	}
	return out
}

// Job is one image to make.
type Job struct {
	Preset Preset
	// Width is zero for the preset's own size.
	Width int
	// FocusX and FocusY say where the focal point is, from 0 to 1.
	FocusX, FocusY float64
}

// Result is an image that was made, with the size of its source as it is shown.
type Result struct {
	Data                      []byte
	SourceWidth, SourceHeight int
}

// Driver makes images. The one that comes with GoCMS needs nothing installed.
type Driver interface {
	// Type is the content type of what it makes.
	Type() string
	Resize(source []byte, job Job) (Result, error)
}

var (
	// ErrUnsupported means that the image should be used as it is.
	ErrUnsupported = errors.New("images: the image can't be resized")
	// ErrTooLarge means that an image would take too much memory.
	ErrTooLarge = errors.New("images: the image has too many pixels to be resized")
)
