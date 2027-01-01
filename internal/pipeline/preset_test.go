package pipeline

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/style"
)

func TestPresetsStyleResizeAndConvert(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(in, "sub"), 0o755))
	jpg := encodeJPEG(t, quadrants(), 95)
	photo := filepath.Join(in, "sub", "photo.v1.jpg")
	require.NoError(t, os.WriteFile(photo, slices.Concat(jpg[:2], iccSegment(t, "../../input/iphone11.jpg"), jpg[2:]), 0o600))
	exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-Orientation#=6", "-ColorSpace#=65535",
		"-ExifImageWidth=120", "-EXIF:SerialNumber=123", "-GPSLatitude=1", "-GPSLatitudeRef=N", photo)
	copyTestdata(t, "turned.heic", filepath.Join(in, "phone.heic"))

	border := &style.Simple{BorderWidth: 20, BorderColor: color.NRGBA{250, 200, 20, 255}}
	half := compress.Size{Width: 500, Height: 80} // of 120x160 with the border
	require.NoError(t, ApplyPresets(t.Context(), PresetOptions{Inputs: []string{in}, Output: out, Workers: 2, Presets: []Preset{
		{Name: "jpeg", Style: border, Size: half, To: "jpeg", Quality: 90},
		{Name: "png", Style: border, Size: half, To: "png", Quality: 90},
		{Name: "webp", Style: border, Size: half, To: "webp", Quality: 90, KeepGPS: true},
		{Name: "auto", To: "auto", Quality: 90},
	}}))

	want := imaging.Clone(imaging.Resize(seen(t, photo), 40, 60, imaging.Lanczos))
	for preset, extension := range map[string]string{"jpeg": ".jpg", "png": ".png", "webp": ".webp"} {
		for _, name := range []string{"sub/photo.v1", "phone"} {
			path := filepath.Join(out, preset, name+extension)
			got := seen(t, path)
			require.Equal(t, image.Pt(60, 80), got.Rect.Size(), path)
			for _, at := range []image.Point{{3, 40}, {57, 40}, {30, 3}, {30, 77}} {
				c := got.NRGBAAt(at.X, at.Y)
				assert.InDeltaSlice(t, []uint8{250, 200, 20}, []uint8{c.R, c.G, c.B}, 10, "%s at %v", path, at)
			}
			for _, at := range []image.Point{{10, 15}, {30, 15}, {10, 45}, {30, 45}} {
				a, b := want.NRGBAAt(at.X, at.Y), got.NRGBAAt(at.X+10, at.Y+10)
				assert.InDeltaSlice(t, []uint8{a.R, a.G, a.B}, []uint8{b.R, b.G, b.B}, 10, "%s at %v", path, at)
			}
			tags := exiftool(t, "-a", "-s", path)
			assert.Regexp(t, `(?m)^Model +: X100`, tags, path)
			assert.NotContains(t, tags, "SerialNumber", path)
			assert.NotContains(t, tags, "P3", path)
			assert.NotContains(t, tags, "Uncalibrated", path)
			assert.NotContains(t, tags, "ExifImageWidth", path)
			assert.Equal(t, preset == "webp", exiftool(t, "-a", "-gps*", path) != "", path)
		}
	}
	assertLooksLike(t, seen(t, photo), out+"/auto/sub/photo.v1.jpg")
	assert.Contains(t, exiftool(t, "-ProfileDescription", out+"/auto/phone.jpg"), "P3", "kept without a style")
}

func TestPresetUnusualPictures(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(in+"/logo.svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40"><rect width="30" height="40" fill="#c83c32"/><rect x="30" width="30" height="40" fill="#3250be"/></svg>`), 0o600))
	require.NoError(t, os.WriteFile(in+"/photo.jpg", encodeJPEG(t, quadrants(), 95), 0o600))
	clear := &style.Simple{BorderWidth: 10, BorderColor: color.Transparent}
	require.NoError(t, ApplyPresets(t.Context(), PresetOptions{Inputs: []string{in}, Output: out, Workers: 2, Presets: []Preset{
		{Name: "box", Style: clear, Size: compress.Size{Width: 200, Height: 200}, To: "auto", Quality: 90},
		{Name: "scale", Style: clear, Size: compress.Size{Scale: 2}, To: "auto", Quality: 90},
	}}))
	assert.Equal(t, 200, seen(t, out+"/box/logo.png").Rect.Dx())
	assert.Equal(t, image.Pt(140, 100), seen(t, out+"/scale/logo.png").Rect.Size(), "drawn at twice the size, not scaled again")
	for _, path := range []string{"/box/logo.png", "/box/photo.png", "/scale/photo.png"} {
		assert.Zero(t, seen(t, out+path).NRGBAAt(2, 2).A, "%s keeps the transparent border", path)
	}
}

func TestPresetFailures(t *testing.T) {
	in := t.TempDir()
	good := filepath.Join(in, "good.jpg")
	require.NoError(t, os.WriteFile(good, encodeJPEG(t, quadrants(), 95), 0o600))
	apply := func(input, out string, presets ...Preset) error {
		return ApplyPresets(t.Context(), PresetOptions{Inputs: []string{input}, Output: out, Workers: 2, Presets: presets})
	}
	first := Preset{Name: "first", To: "jpeg", Quality: 80}

	out := filepath.Join(t.TempDir(), "out")
	assert.ErrorContains(t, apply(in, out, first, Preset{Name: "bad", To: "gif"}), "preset bad: format must be")
	assert.ErrorContains(t, apply(in, out, first, Preset{Name: "bad", To: "png", Quality: 101}), "preset bad: quality")
	assert.NoDirExists(t, out, "checked before the first preset starts")

	// The output folder itself differs, but that of the preset does not.
	parent := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(parent, "first"), 0o755))
	inside := filepath.Join(parent, "first", "a.jpg")
	require.NoError(t, os.WriteFile(inside, encodeJPEG(t, quadrants(), 95), 0o600))
	for _, input := range []string{inside, filepath.Dir(inside)} {
		assert.ErrorContains(t, apply(input, parent, first), "output")
	}

	// Melon needs a shooting time.
	err := apply(in, out, Preset{Name: "melon", Style: &style.Melon{}, To: "jpeg", Quality: 80}, first)
	assert.ErrorContains(t, err, "preset melon: ")
	assert.ErrorContains(t, err, "good.jpg")
	assert.NoFileExists(t, out+"/melon/good.jpg")
	assert.FileExists(t, out+"/first/good.jpg", "other presets continue")
}
