package pipeline

import (
	"encoding/binary"
	"hash/crc32"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rotateOptions(in, out string, angle int) RotateOptions {
	return RotateOptions{Inputs: []string{in}, Output: out, Angle: angle, Workers: 4}
}

func TestRotateFromEveryOrientation(t *testing.T) {
	in := t.TempDir()
	profile := iccSegment(t, "../../input/iphone11.jpg")
	whole := imaging.Resize(quadrants(), 96, 64, imaging.NearestNeighbor) // whole blocks
	jpg := encodeJPEG(t, whole, 95)
	jpg = slices.Concat(jpg[:2], profile, jpg[2:])
	cut := encodeJPEG(t, imaging.Crop(whole, image.Rect(0, 0, 91, 61)), 95)
	for o := range 8 {
		mark := strconv.Itoa(o + 1)
		for name, data := range map[string][]byte{"whole": jpg, "cut": cut, "shot": encodePNG(t, whole)} {
			path := filepath.Join(in, name+mark+".jpg")
			if name == "shot" {
				path = filepath.Join(in, name+mark+".png")
			}
			require.NoError(t, os.WriteFile(path, data, 0o600))
			exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-Orientation#="+mark, "-EXIF:SerialNumber=1",
				"-ExifImageWidth=96", "-ExifImageHeight=64", "-GPSLatitude=1", "-GPSLatitudeRef=N", path)
		}
	}
	photos, err := os.ReadDir(in)
	require.NoError(t, err)

	type change struct {
		mirror bool
		angle  int
	}
	turns := map[change]func(image.Image) image.Image{
		{false, 0}: func(img image.Image) image.Image { return img }, {false, 90}: imaging.Rotate270, {false, 180}: imaging.Rotate180, {false, -90}: imaging.Rotate90, // the library counts counterclockwise
		{true, 0}: func(img image.Image) image.Image { return imaging.FlipH(img) }, {true, 180}: func(img image.Image) image.Image { return imaging.FlipV(img) },
	}
	for change, turn := range turns {
		out, angle := t.TempDir(), change.angle
		opts := rotateOptions(in, out, angle)
		opts.Mirror = change.mirror
		require.NoError(t, Rotate(t.Context(), opts))
		for _, entry := range photos {
			name := entry.Name()
			path := filepath.Join(out, name)
			want, got := imaging.Clone(turn(seen(t, filepath.Join(in, name)))), seen(t, path)
			if !assert.Equal(t, want.Rect.Size(), got.Rect.Size(), "%s by %v", name, change) {
				continue
			}
			if filepath.Ext(name) == ".png" {
				assert.Equal(t, want.Pix, got.Pix, "%s by %v", name, change)
			} else { // decoders smooth colors a bit differently once turned
				assert.Less(t, meanDifference(want, got), 1.0, "%s by %v", name, change)
			}

			if angle != 90 && !change.mirror {
				continue
			}
			tags := exiftool(t, "-a", "-s", "-n", path)
			assert.Contains(t, tags, "X100", name)
			assert.NotContains(t, tags, "SerialNumber", name)
			assert.NotContains(t, tags, "GPS", name)
			if name[0] == 'c' {
				continue
			}
			assert.Regexp(t, `(?m)^Orientation +: 1$`, tags, "%s by %v", name, change)
			assert.Regexp(t, `(?m)^ExifImageWidth +: `+strconv.Itoa(got.Rect.Dx())+`$`, tags, "%s by %v", name, change)
			if name[0] == 'w' {
				assert.Contains(t, tags, "Display P3", name)
			}
		}
	}
}

func TestRotatePNGKeepsColorChunks(t *testing.T) {
	chunk := func(kind, data string) []byte {
		c := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		c = append(c, kind+data...)
		return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE([]byte(kind+data)))
	}
	in, out := t.TempDir(), t.TempDir()
	data := encodePNG(t, quadrants())
	const headerEnd = 8 + 25
	insert := func(name string, extra []byte) {
		require.NoError(t, os.WriteFile(filepath.Join(in, name), slices.Concat(data[:headerEnd], extra, data[headerEnd:]), 0o600))
	}
	insert("p3.png", chunk("cICP", "\x0c\x0d\x00\x01"))
	require.NoError(t, Rotate(t.Context(), rotateOptions(in, out, 90)))
	assert.Equal(t, imaging.Clone(imaging.Rotate270(seen(t, in+"/p3.png"))).Pix, seen(t, out+"/p3.png").Pix)
	assert.NotEqual(t, imaging.Clone(imaging.Rotate270(quadrants())).Pix, seen(t, out+"/p3.png").Pix, "colors are not sRGB")

	insert("animated.png", chunk("acTL", "\x00\x00\x00\x02\x00\x00\x00\x00"))
	assert.ErrorContains(t, Rotate(t.Context(), rotateOptions(in, out, 90)), "animated.png: animated PNG is not supported")
	assert.NoFileExists(t, out+"/animated.png")
}

func TestInputsCanBePhotos(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	for _, name := range []string{"a.png", "b.png", "c.png", "sub/a.png"} {
		writePhoto(t, filepath.Join(in, name), 8)
	}
	a, b := filepath.Join(in, "a.png"), filepath.Join(in, "b.png")
	require.NoError(t, Rotate(t.Context(), RotateOptions{Inputs: []string{a, b}, Output: out, Angle: 90}))
	assert.FileExists(t, out+"/a.png")
	assert.FileExists(t, out+"/b.png")
	assert.NoFileExists(t, out+"/c.png")

	single := func(out string) map[string]error {
		return map[string]error{
			"style":    Run(t.Context(), Options{Inputs: []string{a}, Output: out}, fakeStyle{identity}),
			"compress": Compress(t.Context(), CompressOptions{Inputs: []string{a}, Output: out, Lossless: true}),
			"convert":  Convert(t.Context(), ConvertOptions{Inputs: []string{a}, Output: out, To: "png"}),
			"rotate":   Rotate(t.Context(), rotateOptions(a, out, 90)),
		}
	}
	for name, err := range single(filepath.Join(in, "beside")) { // only the folder of the photo is refused
		assert.NoError(t, err, name)
	}
	before, err := os.ReadFile(a)
	require.NoError(t, err)
	for name, err := range single(in) {
		assert.ErrorContains(t, err, "must be another folder", name)
	}
	after, err := os.ReadFile(a)
	require.NoError(t, err)
	assert.Equal(t, before, after)

	twice := RotateOptions{Inputs: []string{a, filepath.Join(in, "sub")}, Output: out, Angle: 90}
	assert.ErrorContains(t, Rotate(t.Context(), twice), "would both be saved as")
	require.NoError(t, os.WriteFile(filepath.Join(in, "notes.txt"), nil, 0o600))
	assert.ErrorContains(t, Rotate(t.Context(), rotateOptions(in+"/notes.txt", out, 90)), "must be a folder or a file ending in")
	assert.ErrorContains(t, Rotate(t.Context(), rotateOptions(in, filepath.Join(in, "x"), 90)), "outside the input folder")
}
