package compress

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/require"
)

// slimdeer only sees this file, so colors lost here lower the quality unnoticed.
func TestSaveJPEGKeepsFineColors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.Set(x, y, color.NRGBA{uint8(200 * (x % 2)), 90, uint8(200 * (y % 2)), 255})
		}
	}
	path := filepath.Join(t.TempDir(), "a.jpg")
	require.NoError(t, saveJPEG(t.Context(), img, path))
	saved, err := imaging.Open(path)
	require.NoError(t, err)
	got := imaging.Clone(saved)
	for i := range img.Pix {
		require.InDelta(t, img.Pix[i], got.Pix[i], 6)
	}
}
