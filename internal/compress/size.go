package compress

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	maxScale = 10
	maxSide  = 65535 // of a JPEG
)

// Size says how large to make a photo. It keeps its proportions. The zero value
// keeps the size.
type Size struct {
	Scale         float64 // factor, or 0 to use the others
	Width, Height int     // pixels to fit into, 0 for any
	Enlarge       bool    // also enlarge photos smaller than Width and Height
}

// ParseScale parses a factor such as "50%" or "0.5".
func ParseScale(text string) (float64, error) {
	number, percent := strings.CutSuffix(strings.TrimSpace(text), "%")
	scale, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return 0, fmt.Errorf(`scale must be like "50%%" or "0.5", got %q`, text)
	}
	if percent {
		scale /= 100
	}
	if !(scale > 0 && scale <= maxScale) {
		return 0, fmt.Errorf("scale must be above 0%% and up to %d%%, got %q", maxScale*100, text)
	}
	return scale, nil
}

// Check reports sizes that make no sense.
func (s Size) Check() error {
	switch {
	case s.Scale != 0 && (s.Width != 0 || s.Height != 0):
		return errors.New("give either a scale, or a width and height")
	case s.Width < 0 || s.Height < 0 || s.Width > maxSide || s.Height > maxSide:
		return fmt.Errorf("width and height must be from 1 to %d", maxSide)
	}
	return nil
}

// IsZero reports whether s keeps the size of every photo.
func (s Size) IsZero() bool { return s.Scale == 0 && s.Width == 0 && s.Height == 0 }

// Of returns the size for a photo of width and height.
func (s Size) Of(width, height int) (int, int) {
	if s.IsZero() || width <= 0 || height <= 0 {
		return width, height
	}
	scale := s.Scale
	if scale == 0 {
		scale = math.Inf(1)
		if s.Width > 0 {
			scale = float64(s.Width) / float64(width)
		}
		if s.Height > 0 {
			scale = min(scale, float64(s.Height)/float64(height))
		}
		if scale > 1 && !s.Enlarge {
			return width, height
		}
	}
	side := func(pixels int) int { return max(1, int(math.Round(float64(pixels)*scale))) }
	return side(width), side(height)
}
