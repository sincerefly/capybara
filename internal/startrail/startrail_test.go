package startrail

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var black = color.NRGBA{A: 255}

func gray(v uint8) color.NRGBA { return color.NRGBA{R: v, G: v, B: v, A: 255} }

func frame(pixels ...color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, len(pixels), 1))
	for x, c := range pixels {
		img.SetNRGBA(x, 0, c)
	}
	return img
}

func stack(t *testing.T, decay float64, frames ...*image.NRGBA) *image.NRGBA {
	t.Helper()
	s, err := New(decay)
	require.NoError(t, err)
	for _, f := range frames {
		require.NoError(t, s.Add(f))
	}
	img, err := s.Image()
	require.NoError(t, err)
	return img
}

func TestStackKeepsBrightestPixelWhole(t *testing.T) {
	blue, green := color.NRGBA{B: 255, A: 255}, color.NRGBA{G: 100, A: 255}
	for _, decay := range []float64{1, 0.9999} {
		got := stack(t, decay, frame(gray(200), black, blue), frame(black, gray(200), green))
		assert.Equal(t, frame(gray(200), gray(200), green), got, "decay %v", decay)
	}
}

func TestStackFadesOlderFrames(t *testing.T) {
	star := gray(200)
	got := stack(t, 0.5, frame(star, black, black), frame(black, star, black), frame(black, black, star))
	assert.Equal(t, frame(gray(50), gray(100), star), got)

	got = stack(t, 0.5, frame(gray(200), gray(200)), frame(gray(99), gray(101)))
	assert.Equal(t, frame(gray(100), gray(101)), got, "compared after fading")

	got = stack(t, 0, frame(star, black), frame(black, star))
	assert.Equal(t, frame(black, star), got, "decay 0 keeps the last frame")
}

func TestStackFadesWithoutDrift(t *testing.T) {
	frames := []*image.NRGBA{frame(gray(255))}
	for range 255 {
		frames = append(frames, frame(black))
	}
	assert.Equal(t, frame(gray(198)), stack(t, 0.999, frames...)) // 255 * 0.999^255
}

func TestStackIgnoresTransparency(t *testing.T) {
	assert.Equal(t, frame(gray(9)), stack(t, 1, frame(color.NRGBA{R: 9, G: 9, B: 9, A: 7})))
}

func TestStackErrors(t *testing.T) {
	for _, decay := range []float64{-0.1, 1.1, math.NaN()} {
		_, err := New(decay)
		assert.Error(t, err, decay)
	}

	s, err := New(1)
	require.NoError(t, err)
	_, err = s.Image()
	require.Error(t, err, "empty")
	require.NoError(t, s.Add(frame(black)))
	assert.ErrorContains(t, s.Add(frame(black, black)), "(2,1) differs from (1,1)")
}

func BenchmarkAdd(b *testing.B) {
	for name, decay := range map[string]float64{"full": 1, "fading": 0.993} {
		b.Run(name, func(b *testing.B) {
			s, err := New(decay)
			require.NoError(b, err)
			require.NoError(b, s.Add(image.NewNRGBA(image.Rect(0, 0, 6000, 4000))))
			next := image.NewNRGBA(image.Rect(0, 0, 6000, 4000))
			for b.Loop() {
				require.NoError(b, s.Add(next))
			}
		})
	}
}
