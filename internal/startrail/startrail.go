// Package startrail stacks photos of the night sky into star trails.
package startrail

import (
	"errors"
	"fmt"
	"image"
	"math"
)

// Stack keeps, for every pixel, the brightest color seen so far. A color added
// n frames ago counts as decay^n of its brightness, so with a decay below 1
// trails fade towards their older end.
//
// It remembers the original color and the frame it came from, and applies the
// decay on demand: fading a stored bitmap frame by frame would accumulate
// rounding errors.
type Stack struct {
	decay   float64
	frames  int
	best    *image.NRGBA
	born    []uint32  // frame index of every pixel of best; nil without decay
	weights []float32 // weights[n] is decay^n; nil without decay
}

// New returns an empty stack. A decay of 1 keeps trails at full brightness.
func New(decay float64) (*Stack, error) {
	if !(decay >= 0 && decay <= 1) { // also rejects NaN
		return nil, fmt.Errorf("decay must be between 0 and 1, got %v", decay)
	}
	return &Stack{decay: decay}, nil
}

// Add stacks the next frame, in shooting order, and takes ownership of it.
// Transparency is ignored.
func (s *Stack) Add(frame *image.NRGBA) error {
	size := frame.Rect.Size()
	if s.best != nil && size != s.best.Rect.Size() {
		return fmt.Errorf("size %v differs from %v of the first photo", size, s.best.Rect.Size())
	}

	fading := s.decay < 1
	if fading {
		s.weights = append(s.weights, float32(math.Pow(s.decay, float64(s.frames))))
	}
	switch {
	case s.best == nil:
		s.best = frame
		if fading {
			s.born = make([]uint32, size.X*size.Y)
		}
	case fading:
		s.mergeFading(frame)
	default:
		s.merge(frame)
	}
	s.frames++
	return nil
}

func (s *Stack) merge(frame *image.NRGBA) {
	for y := range s.best.Rect.Dy() {
		best, next := row(s.best, y), row(frame, y)
		for i := 0; i < len(best); i += 4 {
			b, n := best[i:i+4:i+4], next[i:i+4:i+4]
			if luma(n) > luma(b) {
				copy(b, n)
			}
		}
	}
}

func (s *Stack) mergeFading(frame *image.NRGBA) {
	width, now := s.best.Rect.Dx(), uint32(s.frames)
	for y := range s.best.Rect.Dy() {
		best, next := row(s.best, y), row(frame, y)
		born := s.born[y*width:][:width]
		for x := range born {
			b, n := best[x*4:][:4:4], next[x*4:][:4:4]
			if float32(luma(n)) > float32(luma(b))*s.weights[now-born[x]] {
				copy(b, n)
				born[x] = now
			}
		}
	}
}

// Image returns the stacked photo, opaque. The stack must not be used afterwards.
func (s *Stack) Image() (*image.NRGBA, error) {
	if s.best == nil {
		return nil, errors.New("no photos to stack")
	}
	width := s.best.Rect.Dx()
	for y := range s.best.Rect.Dy() {
		best := row(s.best, y)
		for x := range width {
			p := best[x*4:][:4:4]
			if s.born != nil {
				weight := s.weights[uint32(s.frames-1)-s.born[y*width+x]]
				for c := range 3 {
					p[c] = uint8(float32(p[c])*weight + 0.5)
				}
			}
			p[3] = 0xff
		}
	}
	return s.best, nil
}

func row(img *image.NRGBA, y int) []uint8 {
	return img.Pix[y*img.Stride:][:img.Rect.Dx()*4]
}

// luma is the Rec. 601 brightness of an RGB pixel, scaled by 1000.
func luma(p []uint8) uint32 {
	return 299*uint32(p[0]) + 587*uint32(p[1]) + 114*uint32(p[2])
}
