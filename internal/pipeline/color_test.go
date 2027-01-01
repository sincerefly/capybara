package pipeline

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// iccSegment returns the JPEG segment holding the color profile of a photo.
func iccSegment(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for pos := 2; pos+4 <= len(data) && data[pos] == 0xff && data[pos+1] != 0xda; {
		end := pos + 2 + int(binary.BigEndian.Uint16(data[pos+2:]))
		if bytes.HasPrefix(data[pos+4:end], []byte("ICC_PROFILE\x00")) {
			return data[pos:end]
		}
		pos = end
	}
	require.Fail(t, "no color profile", path)
	return nil
}

// Saved photos carry no profile, so viewers read them as sRGB: colors of other
// spaces, such as the Display P3 of iPhones, must be converted.
func TestDisplayP3IsConvertedToSRGB(t *testing.T) {
	var photo bytes.Buffer
	p3 := imaging.New(16, 16, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	require.NoError(t, jpeg.Encode(&photo, p3, &jpeg.Options{Quality: 100}))
	plain := photo.Bytes()
	tagged := slices.Concat(plain[:2], iccSegment(t, "../../input/iphone11.jpg"), plain[2:])

	for _, test := range []struct {
		name string
		data []byte
		want [3]float64
	}{
		{"untagged", plain, [3]float64{200, 100, 50}},
		{"display p3", tagged, [3]float64{215, 93, 31}},
	} {
		in, out := t.TempDir(), t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(in, "a.jpg"), test.data, 0o600))
		require.NoError(t, Run(t.Context(), Options{Inputs: []string{in}, Output: out}, fakeStyle{identity}))
		trail := filepath.Join(out, "trail.png")
		require.NoError(t, StarTrail(t.Context(), trailOptions(in, trail)))

		for _, path := range []string{filepath.Join(out, "a.jpg"), trail} {
			file, err := os.Open(path)
			require.NoError(t, err)
			img, _, err := image.Decode(file)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			r, g, b, _ := img.At(8, 8).RGBA()
			got := []float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
			assert.InDeltaSlice(t, test.want[:], got, 3, "%s: %s", test.name, filepath.Base(path))
		}
	}
}
