package pipeline

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/compress"
)

func convertOptions(in, out, to string) ConvertOptions {
	return ConvertOptions{Inputs: []string{in}, Output: out, To: to, Quality: 80, Workers: 4}
}

// quadrants is the picture in testdata, before it is turned.
func quadrants() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	colors := []color.NRGBA{{200, 60, 50, 255}, {60, 170, 80, 255}, {50, 80, 190, 255}, {180, 180, 170, 255}}
	for y := range 80 {
		for x := range 120 {
			img.Set(x, y, colors[y/40*2+x/60])
		}
	}
	return img
}

// seen returns the photo as a viewer shows it: upright and in sRGB.
func seen(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	decoded := filepath.Join(t.TempDir(), "decoded.png")
	switch filepath.Ext(path) {
	case ".avif":
		output, err := exec.Command("heif-convert", path, decoded).CombinedOutput()
		require.NoError(t, err, string(output))
		path = decoded
	case ".webp":
		output, err := exec.Command("dwebp", path, "-o", decoded).CombinedOutput()
		require.NoError(t, err, string(output))
		exiftool(t, "-q", "-overwrite_original", "-tagsFromFile", path, "-ICC_Profile", decoded)
		path = decoded
	}
	img, err := imaging.Open(path)
	require.NoError(t, err)
	return imaging.Clone(img)
}

// assertLooksLike compares the middle of each quadrant, away from the edges
// that compression blurs.
func assertLooksLike(t *testing.T, want *image.NRGBA, path string) {
	t.Helper()
	got := seen(t, path)
	size := want.Rect.Size()
	if !assert.Equal(t, size, got.Rect.Size(), path) {
		return
	}
	for _, at := range []image.Point{{1, 1}, {3, 1}, {1, 3}, {3, 3}} {
		x, y := at.X*size.X/4, at.Y*size.Y/4
		a, b := want.NRGBAAt(x, y), got.NRGBAAt(x, y)
		assert.InDeltaSlice(t, []uint8{a.R, a.G, a.B, a.A}, []uint8{b.R, b.G, b.B, b.A}, 8, "%s at %v: want %v, got %v", path, at, a, b)
	}
}

func copyTestdata(t *testing.T, name, target string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(target, data, 0o600))
}

func TestConvertBetweenAllFormats(t *testing.T) {
	in := t.TempDir()
	profile := iccSegment(t, "../../input/iphone11.jpg")
	jpg := encodeJPEG(t, quadrants(), 95)
	photo, shot := filepath.Join(in, "photo.jpg"), filepath.Join(in, "shot.png")
	require.NoError(t, os.WriteFile(photo, slices.Concat(jpg[:2], profile, jpg[2:]), 0o600))
	require.NoError(t, os.WriteFile(shot, encodePNG(t, quadrants()), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-tagsFromFile", photo, "-ICC_Profile", shot)
	exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-EXIF:SerialNumber=123", "-Orientation#=6",
		"-GPSLatitude=1", "-GPSLatitudeRef=N", photo, shot)
	copyTestdata(t, "turned.heic", filepath.Join(in, "phone.HEIC"))
	copyTestdata(t, "turned.heic", filepath.Join(in, "misnamed.jpg"))
	// As saved by Chrome from a Display P3 canvas.
	named := bytes.Replace(profile, []byte("Display P3"), []byte("sRGB in P3"), 1)
	require.NotEqual(t, profile, named)
	chrome := filepath.Join(in, "chrome.jpg")
	require.NoError(t, os.WriteFile(chrome, slices.Concat(jpg[:2], named, jpg[2:]), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-Orientation#=6", "-GPSLatitude=1", "-GPSLatitudeRef=N", chrome)

	want := seen(t, photo)
	require.Equal(t, image.Pt(80, 120), want.Rect.Size())

	names := []string{"photo", "shot", "phone", "misnamed", "chrome"}
	check := func(out, extension string, keepGPS bool) {
		for _, name := range names {
			path := filepath.Join(out, name+extension)
			require.FileExists(t, path)
			assertLooksLike(t, want, path)
			tags := exiftool(t, "-a", "-s", path)
			assert.Regexp(t, `(?m)^Model +: X100`, tags, path)
			assert.NotContains(t, tags, "SerialNumber", path)
			assert.Equal(t, keepGPS, exiftool(t, "-a", "-gps*", path) != "", path)
		}
	}
	converted := map[string]string{}
	for to, extension := range map[string]string{"jpeg": ".jpg", "PNG": ".png", "webp": ".webp", "avif": ".avif"} {
		converted[to] = t.TempDir()
		opts := convertOptions(in, converted[to], to)
		opts.KeepGPS = true
		require.NoError(t, Convert(t.Context(), opts))
		check(converted[to], extension, true)
	}
	for _, from := range []string{"webp", "avif"} { // AVIF is too slow to write again
		for to, extension := range map[string]string{"jpg": ".jpg", "png": ".png", "webp": ".webp"} {
			out := t.TempDir()
			require.NoError(t, Convert(t.Context(), convertOptions(converted[from], out, to)))
			check(out, extension, false)
		}
	}

	for _, path := range []string{converted["jpeg"] + "/phone.jpg", converted["PNG"] + "/photo.png", converted["webp"] + "/shot.webp"} {
		assert.Contains(t, exiftool(t, "-ProfileDescription", path), "P3", path)
	}
	assert.Equal(t, pixels(t, photo).Pix, pixels(t, filepath.Join(converted["jpeg"], "photo.jpg")).Pix, "copied")
}

func TestConvertUnusualPhotos(t *testing.T) {
	in := t.TempDir()

	transparent, onWhite := quadrants(), quadrants()
	for y := range 80 {
		for x := range 60 {
			transparent.Set(x, y, color.Transparent)
			onWhite.Set(x, y, color.White)
		}
	}
	require.NoError(t, imaging.Save(transparent, filepath.Join(in, "transparent.png")))
	copyTestdata(t, "two.heic", filepath.Join(in, "two.heic"))

	// Darker than its values say, as its gamma is 3.
	profile := make([]byte, 192) // header, white point and gray curve
	profile[3] = 192
	copy(profile[8:], "\x02\x10\x00\x00mntrGRAYXYZ ")
	copy(profile[36:], "acsp")
	copy(profile[68:], "\x00\x00\xf6\xd6\x00\x01\x00\x00\x00\x00\xd3\x2d")
	copy(profile[128:], "\x00\x00\x00\x02wtpt\x00\x00\x00\x9c\x00\x00\x00\x14kTRC\x00\x00\x00\xb0\x00\x00\x00\x0e")
	copy(profile[156:], "XYZ \x00\x00\x00\x00\x00\x00\xf6\xd6\x00\x01\x00\x00\x00\x00\xd3\x2d")
	copy(profile[176:], "curv\x00\x00\x00\x00\x00\x00\x00\x01\x03\x00")
	icc := filepath.Join(t.TempDir(), "gray.icc")
	require.NoError(t, os.WriteFile(icc, profile, 0o600))
	gray := image.NewGray(image.Rect(0, 0, 120, 80))
	draw.Draw(gray, gray.Rect, quadrants(), image.Point{}, draw.Src)
	require.NoError(t, os.WriteFile(filepath.Join(in, "gray-jpeg.jpg"), encodeJPEG(t, gray, 95), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "gray-png.png"), encodePNG(t, gray), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-ICC_Profile<="+icc, in+"/gray-jpeg.jpg", in+"/gray-png.png")
	darker := seen(t, in+"/gray-png.png")
	require.Less(t, darker.Pix[0], gray.Pix[0]-10)

	for to, extension := range map[string]string{"webp": ".webp", "avif": ".avif", "jpeg": ".jpg"} {
		out := t.TempDir()
		require.NoError(t, Convert(t.Context(), convertOptions(in, out, to)))
		assertLooksLike(t, quadrants(), filepath.Join(out, "two"+extension))
		assertLooksLike(t, darker, filepath.Join(out, "gray-png"+extension))
		assertLooksLike(t, darker, filepath.Join(out, "gray-jpeg"+extension))
		if to == "jpeg" {
			assertLooksLike(t, onWhite, filepath.Join(out, "transparent.jpg"))
		} else {
			seen := seen(t, filepath.Join(out, "transparent"+extension))
			assert.InDelta(t, 0, seen.NRGBAAt(30, 40).A, 8)
			assert.InDelta(t, 255, seen.NRGBAAt(90, 40).A, 8)
			assert.NotContains(t, exiftool(t, "-s", filepath.Join(out, "gray-jpeg"+extension)), "GRAY")
		}
	}
}

func TestConvertFailures(t *testing.T) {
	in := t.TempDir()
	copyTestdata(t, "turned.heic", filepath.Join(in, "a.heic"))
	require.NoError(t, os.WriteFile(filepath.Join(in, "bad.heic"), []byte("bad"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "bad2.png"), []byte("bad"), 0o600))

	for _, to := range []string{"", "heic", "gif"} {
		assert.ErrorContains(t, Convert(t.Context(), convertOptions(in, t.TempDir(), to)), "format must be")
	}
	assert.ErrorContains(t, Convert(t.Context(), convertOptions(in, in, "webp")), "outside the input folder")

	for to, extension := range map[string]string{"webp": ".webp", "jpeg": ".jpg", "png": ".png"} {
		out := t.TempDir()
		err := Convert(t.Context(), convertOptions(in, out, to))
		assert.ErrorContains(t, err, "bad.heic")
		assert.FileExists(t, filepath.Join(out, "a"+extension), "others continue")
		assert.NoFileExists(t, filepath.Join(out, "bad"+extension))
	}

	copyTestdata(t, "turned.heic", filepath.Join(in, "A.JPG"))
	out := filepath.Join(t.TempDir(), "out")
	assert.ErrorContains(t, Convert(t.Context(), convertOptions(in, out, "webp")), "would both be saved as")
	require.NoError(t, os.Remove(filepath.Join(in, "A.JPG")))

	bin := t.TempDir()
	path, err := exec.LookPath("exiftool")
	require.NoError(t, err)
	require.NoError(t, os.Symlink(path, filepath.Join(bin, "exiftool")))
	t.Setenv("PATH", bin)
	err = Convert(t.Context(), convertOptions(in, out, "avif"))
	assert.ErrorContains(t, err, "brew install libheif")
	assert.ErrorContains(t, err, "brew install heydeer/tap/slimdeer")
	assert.NoDirExists(t, out)
}

func TestConvertAutoChoosesByPicture(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	// A photo has noise and soft transitions, a chart has neither.
	photo := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	scene(photo)
	random := rand.New(rand.NewPCG(1, 2))
	for i := range photo.Pix {
		if i%4 != 3 {
			photo.Pix[i] = uint8(max(0, min(255, int(photo.Pix[i])+random.IntN(25)-12)))
		}
	}
	chart := imaging.New(320, 240, color.White)
	for i := range 16 {
		bar := image.Rect(i*20+4, 230-i*13, i*20+16, 230)
		draw.Draw(chart, bar, image.NewUniform(color.NRGBA{uint8(i * 15), 90, 200, 255}), image.Point{}, draw.Src)
	}
	transparent := imaging.Clone(photo)
	for i := 3; i < len(transparent.Pix)/2; i += 4 {
		transparent.Pix[i] = 0
	}
	for name, img := range map[string]image.Image{"photo.v1.png": photo, "chart.png": chart, "transparent.png": transparent} {
		require.NoError(t, os.WriteFile(filepath.Join(in, name), encodePNG(t, img), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(in, "camera.jpg"), encodeJPEG(t, photo, 97), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "small.jpg"), encodeJPEG(t, photo, 10), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-GPSLatitude=1", in)
	copyTestdata(t, "turned.heic", filepath.Join(in, "phone.heic"))

	require.NoError(t, Convert(t.Context(), convertOptions(in, out, "auto")))
	entries, err := os.ReadDir(out)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.Equal(t, []string{"camera.jpg", "chart.png", "phone.jpg", "photo.v1.jpg", "small.jpg", "transparent.png"}, names)

	assert.Less(t, meanDifference(photo, seen(t, out+"/photo.v1.jpg")), 8.0)
	assert.Less(t, meanDifference(chart, seen(t, out+"/chart.png")), 3.0)
	assert.Zero(t, seen(t, out+"/transparent.png").NRGBAAt(10, 10).A)
	assert.True(t, slices.Equal(seen(t, in+"/small.jpg").Pix, seen(t, out+"/small.jpg").Pix), "small.jpg would hardly get smaller")
	for _, name := range names {
		tags := exiftool(t, "-a", "-s", filepath.Join(out, name))
		assert.Contains(t, tags, "X100", name)
		assert.NotContains(t, tags, "GPS", name)
	}

	opts := convertOptions(in, t.TempDir(), "AUTO")
	opts.Size = compress.Size{Width: 100, Height: 100}
	require.NoError(t, Convert(t.Context(), opts))
	assert.Equal(t, image.Pt(100, 75), seen(t, opts.Output+"/chart.png").Rect.Size())

	copyTestdata(t, "turned.heic", filepath.Join(in, "chart.heic"))
	assert.ErrorContains(t, Convert(t.Context(), convertOptions(in, t.TempDir(), "auto")), "would both be saved as")
}
