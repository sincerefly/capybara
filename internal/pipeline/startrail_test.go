package pipeline

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/exif"
)

// writeFrame saves a black strip with a white star at x.
func writeFrame(t *testing.T, path string, width, x int) {
	t.Helper()
	img := imaging.New(width, 1, color.Black)
	img.Set(x, 0, color.White)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, imaging.Save(img, path))
}

func trailOptions(in, out string) StarTrailOptions {
	return StarTrailOptions{Input: in, Output: out, Decay: 1, Sort: SortName, Overwrite: true, Workers: 3}
}

func TestStarTrailFadesInNumericOrder(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "new/trail.png")
	names := []string{"100/f2.png", "100/f10.png", "101/f1.png", "101/f3.png", "101/f20.png"}
	for x, name := range names {
		writeFrame(t, filepath.Join(in, name), len(names), x)
	}
	for _, workers := range []int{0, 1, 3, 10} {
		opts := trailOptions(in, out)
		opts.Decay, opts.Workers = 0.5, workers
		require.NoError(t, StarTrail(t.Context(), opts))

		img, err := imaging.Open(out)
		require.NoError(t, err)
		var got []uint8
		for x := range names {
			got = append(got, color.GrayModel.Convert(img.At(x, 0)).(color.Gray).Y)
		}
		assert.Equal(t, []uint8{16, 32, 64, 128, 255}, got, "workers %d", workers)
	}
}

func TestStarTrailFailuresLeaveOutputUntouched(t *testing.T) {
	out := filepath.Join(t.TempDir(), "trail.png")
	require.NoError(t, os.WriteFile(out, []byte("previous"), 0o600))

	in := t.TempDir()
	writeFrame(t, filepath.Join(in, "1.png"), 2, 0)
	assertFails := func(want string, change func(*StarTrailOptions)) {
		t.Helper()
		opts := trailOptions(in, out)
		change(&opts)
		assert.ErrorContains(t, StarTrail(t.Context(), opts), want)
	}
	assertFails("decay", func(o *StarTrailOptions) { o.Decay = 2 })
	assertFails("sort", func(o *StarTrailOptions) { o.Sort = "size" })
	assertFails("ending in", func(o *StarTrailOptions) { o.Output = "output" })
	assertFails("no photos", func(o *StarTrailOptions) { o.Input = t.TempDir() })
	assertFails("input folder", func(o *StarTrailOptions) { o.Input = filepath.Join(in, "missing") })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, StarTrail(ctx, trailOptions(in, out)), context.Canceled)

	writeFrame(t, filepath.Join(in, "2.png"), 3, 0)
	assertFails("2.png: size", func(*StarTrailOptions) {})
	require.NoError(t, os.WriteFile(filepath.Join(in, "2.png"), []byte("x"), 0o600))
	assertFails("2.png: open image", func(*StarTrailOptions) {})

	content, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "previous", string(content))
}

func TestStarTrailRejectsOutputInsideInput(t *testing.T) {
	in := t.TempDir()
	writeFrame(t, filepath.Join(in, "1.png"), 1, 0)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(in, link))

	for _, out := range []string{
		filepath.Join(in, "1.png"), filepath.Join(in, "new/deep/trail.png"), filepath.Join(link, "trail.png"),
	} {
		assert.ErrorContains(t, StarTrail(t.Context(), trailOptions(in, out)), "outside the input", out)
	}
	t.Chdir(in)
	assert.ErrorContains(t, StarTrail(t.Context(), trailOptions(".", "trail.png")), "outside the input")
}

func TestStarTrailUprightsPhotos(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "trail.jpg")
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 16, 8)), filepath.Join(in, "1.jpg")))
	data, err := os.ReadFile(filepath.Join(in, "1.jpg"))
	require.NoError(t, err)
	// APP1 segment with a single big-endian tag: Orientation (0x0112) = 6.
	app1 := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01" +
		"\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	data = slices.Concat(data[:2], []byte(app1), data[2:])
	require.NoError(t, os.WriteFile(filepath.Join(in, "1.jpg"), data, 0o600))

	require.NoError(t, StarTrail(t.Context(), trailOptions(in, out)))
	img, err := imaging.Open(out)
	require.NoError(t, err)
	assert.Equal(t, image.Pt(8, 16), img.Bounds().Size())
}

func TestSortByTaken(t *testing.T) {
	taken := func(date string) exif.Result { return exif.Result{Info: exif.Info{CreateDate: date}} }
	// The camera counter wrapped from 9999 to 0001.
	paths := []string{"0001.jpg", "0002.jpg", "9998.jpg", "9999.jpg"}
	results := []exif.Result{
		taken("2024:05:21 00:00:01"), taken("2024:05:21 00:00:01"),
		taken("2024:05:20 23:59:01"), taken("2024:05:20 23:59:31"),
	}
	sorted, err := sortByTaken(paths, results)
	require.NoError(t, err)
	assert.Equal(t, []string{"9998.jpg", "9999.jpg", "0001.jpg", "0002.jpg"}, sorted)

	results[1] = taken("")
	_, err = sortByTaken(paths, results)
	assert.ErrorContains(t, err, "0002.jpg")
}

func TestNaturalCompare(t *testing.T) {
	want := []string{"IMG_01.jpg", "IMG_1.jpg", "IMG_2.jpg", "IMG_010.jpg", "IMG_10a.jpg", "IMG_99999999999999999999.jpg", "a", "a1"}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, naturalCompare)
	assert.Equal(t, want, got)
}
