package pipeline

import (
	"bytes"
	"image"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertColorsMatchesTransformOfEveryPixel(t *testing.T) {
	transform := func(r, g, b float64) (float64, float64, float64) { return b * 1.2, r - 0.1, g }
	random := rand.New(rand.NewPCG(1, 2))
	// Many more colors than remembered, and fewer rows than CPUs.
	for _, size := range []image.Point{{700, 500}, {5, 1}} {
		img := image.NewNRGBA(image.Rectangle{Max: size})
		for i := range img.Pix {
			img.Pix[i] = uint8(random.Uint32())
		}
		want := make([]uint8, 0, len(img.Pix))
		for i := 0; i < len(img.Pix); i += 4 {
			p := img.Pix[i:]
			r, g, b := transform(float64(p[0])/255, float64(p[1])/255, float64(p[2])/255)
			want = append(want, to8Bits(r), to8Bits(g), to8Bits(b), p[3])
		}
		convertColors(img, transform)
		assert.Equal(t, want, img.Pix)
	}
}

func TestOpenMatchesImaging(t *testing.T) {
	colors := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range colors.Pix {
		colors.Pix[i] = uint8(random.Uint32()) | uint8(i%4/3*255) // opaque
	}
	var jpg, png bytes.Buffer
	require.NoError(t, imaging.Encode(&jpg, colors, imaging.JPEG))
	require.NoError(t, imaging.Encode(&png, colors, imaging.PNG))
	plain := jpg.Bytes()

	for name, data := range map[string][]byte{
		"plain":        plain,
		"display p3":   slices.Concat(plain[:2], iccSegment(t, "../../input/iphone11.jpg"), plain[2:]),
		"misnamed png": png.Bytes(),
	} {
		path := filepath.Join(t.TempDir(), "a.jpg")
		require.NoError(t, os.WriteFile(path, data, 0o600))
		want, err := imaging.Open(path)
		require.NoError(t, err)
		got, err := open(path)
		require.NoError(t, err)
		a, b := imaging.Clone(want), imaging.Clone(got)
		require.Equal(t, a.Rect, b.Rect, name)
		difference := 0
		for i := range a.Pix {
			difference += max(int(a.Pix[i])-int(b.Pix[i]), int(b.Pix[i])-int(a.Pix[i]))
		}
		assert.Less(t, float64(difference)/float64(len(a.Pix)), 0.5, name)
	}
}
