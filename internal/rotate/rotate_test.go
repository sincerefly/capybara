package rotate

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTurned(t *testing.T) {
	turn := func(o Orientation, angle int) Orientation {
		angle, err := ParseAngle(angle)
		require.NoError(t, err)
		return o.Turned(angle)
	}
	assert.Equal(t, Rotate90, turn(Upright, 90))
	assert.Equal(t, Rotate270, turn(Upright, -90))
	assert.Equal(t, Upright, turn(Rotate90, 270))
	assert.Equal(t, Rotate180, turn(Rotate90, 450))
	assert.Equal(t, FlipVertical, turn(FlipHorizontal, 180))
	for _, angle := range []int{1, 45, -89} {
		_, err := ParseAngle(angle)
		assert.Error(t, err)
	}
}

func TestMirrored(t *testing.T) {
	for o, want := range map[Orientation]Orientation{ // as in the table below
		Upright: FlipHorizontal, Rotate180: FlipVertical, Transpose: Rotate90, Transverse: Rotate270,
	} {
		assert.Equal(t, want, o.Mirrored())
		assert.Equal(t, o, want.Mirrored())
	}
}

// Each result is written as rows of the numbers of the source pixels:
//
//	1 2 3
//	4 5 6
func TestPNGKeepsEveryTypeAndPixel(t *testing.T) {
	want := map[Orientation][][]int{
		Upright:        {{1, 2, 3}, {4, 5, 6}},
		FlipHorizontal: {{3, 2, 1}, {6, 5, 4}},
		Rotate180:      {{6, 5, 4}, {3, 2, 1}},
		FlipVertical:   {{4, 5, 6}, {1, 2, 3}},
		Transpose:      {{1, 4}, {2, 5}, {3, 6}},
		Rotate90:       {{4, 1}, {5, 2}, {6, 3}},
		Transverse:     {{6, 3}, {5, 2}, {4, 1}},
		Rotate270:      {{3, 6}, {2, 5}, {1, 4}},
	}
	rect := image.Rect(0, 0, 3, 2)
	palette := make(color.Palette, 7)
	for i := range palette {
		palette[i] = color.NRGBA{uint8(i * 30), 0, 9, 255}
	}
	type settable interface {
		image.Image
		Set(x, y int, c color.Color)
	}
	for name, img := range map[string]settable{
		"gray": image.NewGray(rect), "gray16": image.NewGray16(rect), "palette": image.NewPaletted(rect, palette),
		"rgb": image.NewRGBA(rect), "alpha": image.NewNRGBA(rect), "rgb16": image.NewRGBA64(rect), "alpha16": image.NewNRGBA64(rect),
	} {
		alpha := uint16(0xffff)
		if name == "alpha" || name == "alpha16" {
			alpha = 0x8181
		}
		for i := range 6 {
			img.Set(i%3, i/3, color.NRGBA64{uint16(i+1)*0x1e1e + 0x0100, 7, 0x0909, alpha})
		}
		source, target := filepath.Join(t.TempDir(), "a.png"), filepath.Join(t.TempDir(), "b.png")
		file, err := os.Create(source)
		require.NoError(t, err)
		require.NoError(t, png.Encode(file, img))
		require.NoError(t, file.Close())
		before := decode(t, source)

		for o, rows := range want {
			require.NoError(t, PNG(source, target, o))
			after := decode(t, target)
			require.Equal(t, image.Pt(len(rows[0]), len(rows)), after.Bounds().Size(), "%s %d", name, o)
			assert.IsType(t, before, after, name)
			for y, row := range rows {
				for x, number := range row {
					assert.Equal(t, before.At((number-1)%3, (number-1)/3), after.At(x, y), "%s %d at %d,%d", name, o, x, y)
				}
			}
		}
	}
}

func decode(t *testing.T, path string) image.Image {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	img, err := png.Decode(file)
	require.NoError(t, err)
	return img
}
