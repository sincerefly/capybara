package exif

import (
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/barasher/go-exiftool"
	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fields(t *testing.T, path string) map[string]any {
	t.Helper()
	et, err := exiftool.NewExiftool(exiftool.NoPrintConversion())
	require.NoError(t, err)
	meta := et.ExtractMetadata(path)[0]
	require.NoError(t, et.Close())
	require.NoError(t, meta.Err)
	return meta.Fields
}

func gpsTags(fields map[string]any) (tags []string) {
	for name := range fields {
		if strings.HasPrefix(name, "GPS") {
			tags = append(tags, name)
		}
	}
	return tags
}

func TestCopy(t *testing.T) {
	if !Installed() {
		t.Skip("exiftool is not installed")
	}
	// Characters with a meaning to exiftool.
	dir := filepath.Join(t.TempDir(), "-100%d #1")
	require.NoError(t, os.Mkdir(dir, 0o755))
	source := filepath.Join(dir, "source.jpg")
	data, err := os.ReadFile("../../input/iphone-se.jpg")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(source, data, 0o600))
	output, err := exec.Command("exiftool", "-q", "-overwrite_original",
		"-GPS:GPSLatitude=1", "-GPS:GPSLatitudeRef=N", "-XMP-exif:GPSLatitude=1", "-XMP-exif:GPSLongitude=2",
		"-EXIF:SerialNumber=1", "-EXIF:LensSerialNumber=2", "-EXIF:CameraSerialNumber=3", source).CombinedOutput()
	require.NoError(t, err, string(output))

	original := fields(t, source)
	require.NotEmpty(t, gpsTags(original))
	require.EqualValues(t, 6, original["Orientation"])

	size := image.Pt(30, 20)
	for _, name := range []string{"target.jpg", "target.png"} {
		copied := func(opts CopyOptions) map[string]any {
			target := filepath.Join(dir, name)
			require.NoError(t, imaging.Save(image.NewRGBA(image.Rectangle{Max: size}), target))
			opts.Size = size
			require.NoError(t, Copy(source, target, opts))
			_, err := imaging.Open(target)
			require.NoError(t, err, "still a valid photo")
			return fields(t, target)
		}

		got := copied(CopyOptions{})
		for _, tag := range []string{"Make", "Model", "LensModel", "DateTimeOriginal", "ExposureTime", "FNumber", "ISO"} {
			assert.Equal(t, original[tag], got[tag], "%s: %s", name, tag)
		}
		assert.EqualValues(t, 1, got["Orientation"], name)
		assert.EqualValues(t, 1, got["ColorSpace"], name)
		assert.EqualValues(t, size.X, got["ExifImageWidth"], name)
		assert.EqualValues(t, size.Y, got["ExifImageHeight"], name)
		assert.Empty(t, gpsTags(got), name)
		for _, tag := range []string{
			"SerialNumber", "LensSerialNumber", "CameraSerialNumber",
			"ThumbnailImage", "SubjectArea",
			"RunTimeValue", // an Apple maker note
		} {
			assert.Contains(t, original, tag)
			assert.NotContains(t, got, tag, name)
		}

		assert.Contains(t, copied(CopyOptions{KeepGPS: true}), "GPSLatitude", name)

		stacked := copied(CopyOptions{Stacked: true})
		assert.NotContains(t, stacked, "ExposureTime", name)
		assert.NotContains(t, stacked, "ShutterSpeed", name)
		assert.Equal(t, original["DateTimeOriginal"], stacked["DateTimeOriginal"], name)
	}

	missing := filepath.Join(dir, "missing.jpg")
	assert.ErrorContains(t, Copy(source, missing, CopyOptions{}), "missing.jpg")
	assert.ErrorIs(t, Copy(missing, source, CopyOptions{}), os.ErrNotExist)
}
