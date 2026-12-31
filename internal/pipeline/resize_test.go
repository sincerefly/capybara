package pipeline

import (
	"bytes"
	"compress/gzip"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/compress"
)

func TestResizeKeepsFormat(t *testing.T) {
	in, seed := t.TempDir(), t.TempDir()
	large := imaging.Resize(quadrants(), 240, 160, imaging.NearestNeighbor)
	jpg := encodeJPEG(t, large, 95)
	photo := filepath.Join(seed, "a.jpg")
	require.NoError(t, os.WriteFile(photo, slices.Concat(jpg[:2], iccSegment(t, "../../input/iphone11.jpg"), jpg[2:]), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-Orientation#=6", "-GPSLatitude=1", "-GPSLatitudeRef=N", photo)
	names := []string{"jpeg/a.jpg", "png/a.png", "webp/a.webp"} // AVIF is slow, and prepared like these
	for _, name := range names {
		require.NoError(t, Convert(t.Context(), convertOptions(seed, filepath.Join(in, filepath.Dir(name)), filepath.Dir(name))))
	}
	want := imaging.Clone(imaging.Resize(seen(t, photo), 80, 120, imaging.Lanczos)) // turned

	resize := func(size compress.Size) string {
		out := t.TempDir()
		opts := convertOptions(in, out, "")
		opts.Size = size
		require.NoError(t, Resize(t.Context(), opts))
		return out
	}
	for _, size := range []compress.Size{{Scale: 0.5}, {Width: 80}, {Width: 500, Height: 120}} {
		out := resize(size)
		for _, name := range names {
			path := filepath.Join(out, name)
			assertLooksLike(t, want, path)
			assert.Equal(t, compress.FormatOfName(name), compress.FormatOf(path))
			tags := exiftool(t, "-a", "-s", path)
			assert.Contains(t, tags, "X100", name)
			assert.NotContains(t, tags, "GPS", name)
			assert.Contains(t, tags, "Display P3", name)
		}
	}

	out := resize(compress.Size{Width: 1000}) // not enlarged, and so not compressed again
	for _, name := range names {
		assert.Equal(t, seen(t, filepath.Join(in, name)).Pix, seen(t, filepath.Join(out, name)).Pix, name)
	}
	out = resize(compress.Size{Width: 320, Enlarge: true})
	for _, name := range names {
		assert.Equal(t, image.Pt(320, 480), seen(t, filepath.Join(out, name)).Rect.Size(), name)
	}
}

func TestConvertCanResize(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	copyTestdata(t, "turned.heic", filepath.Join(in, "a.heic"))
	require.NoError(t, os.WriteFile(filepath.Join(in, "b.jpg"), encodeJPEG(t, quadrants(), 95), 0o600))
	opts := convertOptions(in, out, "jpeg")
	opts.Size = compress.Size{Width: 60, Height: 60}
	require.NoError(t, Convert(t.Context(), opts))
	assert.Equal(t, image.Pt(40, 60), seen(t, out+"/a.jpg").Rect.Size())
	assert.Equal(t, image.Pt(60, 40), seen(t, out+"/b.jpg").Rect.Size())

	copyTestdata(t, "turned.heic", filepath.Join(in, "misnamed.jpg"))
	assert.ErrorContains(t, Resize(t.Context(), opts), "misnamed.jpg is a HEIC photo")
	opts.Size = compress.Size{}
	assert.ErrorContains(t, Resize(t.Context(), opts), "give a scale, width or height")
}

func TestConvertSVG(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40">
<rect width="30" height="40" fill="#c83c32"/><rect x="30" width="30" height="20" fill="#3250be"/></svg>`
	in := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(in, "logo.svg"), []byte(svg), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "plain.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 60 40"><rect width="60" height="40" fill="#3250be"/></svg>`), 0o600))
	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, err := w.Write([]byte(svg))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	require.NoError(t, os.WriteFile(filepath.Join(in, "zipped.svgz"), zipped.Bytes(), 0o600))

	drawn := func(width int, background color.Color) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, width, width*2/3))
		draw.Draw(img, img.Rect, image.NewUniform(background), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(0, 0, width/2, width*2/3), image.NewUniform(color.NRGBA{200, 60, 50, 255}), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(width/2, 0, width, width/3), image.NewUniform(color.NRGBA{50, 80, 190, 255}), image.Point{}, draw.Src)
		return img
	}
	for size, width := range map[compress.Size]int{{}: 60, {Scale: 2.5}: 150, {Width: 600}: 600, {Width: 900, Height: 200}: 300} {
		for to, extension := range map[string]string{"png": ".png", "jpeg": ".jpg", "webp": ".webp", "avif": ".avif"} {
			if to == "avif" && size != (compress.Size{}) {
				continue // slow, and prepared like the others
			}
			out := t.TempDir()
			opts := convertOptions(in, out, to)
			opts.Size = size
			require.NoError(t, Convert(t.Context(), opts), "%s %+v", to, size)
			assert.Equal(t, width, seen(t, filepath.Join(out, "plain"+extension)).Rect.Dx(), "%s %+v", to, size)
			for _, name := range []string{"logo", "zipped"} {
				path := filepath.Join(out, name+extension)
				if to == "jpeg" {
					assertLooksLike(t, drawn(width, color.White), path)
					continue
				}
				got := seen(t, path)
				require.Equal(t, width, got.Rect.Dx(), path)
				assert.InDelta(t, 0, got.NRGBAAt(width*3/4, width/2).A, 8, "transparent")
				if to == "png" { // edges stay sharp at any size
					assert.Equal(t, color.NRGBA{200, 60, 50, 255}, got.NRGBAAt(width/2-1, 5))
					assert.Equal(t, color.NRGBA{50, 80, 190, 255}, got.NRGBAAt(width/2, 5))
				}
			}
		}
	}

	require.NoError(t, os.WriteFile(filepath.Join(in, "bad.svg"), []byte("bad"), 0o600))
	out := t.TempDir()
	assert.ErrorContains(t, Convert(t.Context(), convertOptions(in, out, "png")), "bad.svg")
	assert.FileExists(t, out+"/logo.png")
	assert.NoFileExists(t, out+"/bad.png")
}
