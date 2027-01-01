package pipeline

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/compress"
)

// focal35 and the 480x360 pixels of photos give a focal length of 360 pixels.
const (
	focal35 = 25.96
	focalPx = 360.0
)

// surroundings returns the color seen in every direction: smooth random spots of several sizes.
func surroundings(seed uint64) func(longitude, latitude float64) [3]float64 {
	random := rand.New(rand.NewPCG(seed, 2))
	const size = 256
	var grid [3][size][size]float64
	for c := range grid {
		for y := range size {
			for x := range size {
				grid[c][y][x] = random.Float64()
			}
		}
	}
	return func(longitude, latitude float64) (out [3]float64) {
		for _, scale := range []float64{6, 17, 41} {
			x, y := longitude*scale+size*4, latitude*scale+size*4
			x0, y0 := math.Floor(x), math.Floor(y)
			fx, fy := x-x0, y-y0
			fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
			for c := range out {
				at := func(dx, dy int) float64 { return grid[c][(int(y0)+dy)%size][(int(x0)+dx)%size] }
				top := at(0, 0)*(1-fx) + at(1, 0)*fx
				bottom := at(0, 1)*(1-fx) + at(1, 1)*fx
				out[c] += (top*(1-fy) + bottom*fy) * 75
			}
		}
		return out
	}
}

func toColor(c [3]float64) color.NRGBA {
	return color.NRGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255}
}

// shoot returns a photo taken with the camera turned to the right by yaw degrees.
func shoot(world func(float64, float64) [3]float64, yaw float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 480, 360))
	for y := range 360 {
		for x := range 480 {
			dx, dy := (float64(x)-239.5)/focalPx, (float64(y)-179.5)/focalPx
			img.SetNRGBA(x, y, toColor(world(math.Atan(dx)+yaw*math.Pi/180, math.Atan2(dy, math.Hypot(dx, 1)))))
		}
	}
	return img
}

func TestPanorama(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	world := surroundings(1)
	var photos []string
	for i, yaw := range []float64{25, -25, 0} { // names do not follow the order, times do
		path := filepath.Join(in, fmt.Sprintf("%d.png", i))
		require.NoError(t, os.WriteFile(path, encodePNG(t, shoot(world, yaw)), 0o600))
		exiftool(t, "-q", "-overwrite_original", "-Model=X100", fmt.Sprintf("-FocalLengthIn35mmFormat=%v", math.Round(focal35)),
			fmt.Sprintf("-CreateDate=2027:01:01 12:00:%02.0f", yaw+30), "-GPSLatitude=1", "-GPSLatitudeRef=N", path)
		photos = append(photos, path)
	}
	// The middle one is marked as turned.
	require.NoError(t, Rotate(t.Context(), rotateOptions(photos[2], filepath.Join(in, "turned"), 90)))
	require.NoError(t, os.Rename(filepath.Join(in, "turned", "2.png"), photos[2]))
	require.NoError(t, os.Remove(filepath.Join(in, "turned")))
	exiftool(t, "-q", "-overwrite_original", "-Orientation#=8", photos[2])

	options := func(name string) PanoramaOptions {
		return PanoramaOptions{Inputs: []string{in}, Output: filepath.Join(out, name), Quality: 90, Workers: 4}
	}
	whole := options("whole.png")
	whole.NoCrop = true
	require.NoError(t, Panorama(t.Context(), whole))
	img := seen(t, whole.Output)
	size := img.Rect.Size()
	assert.InDelta(t, focalPx*(50*math.Pi/180+2*math.Atan(240/focalPx)), size.X, 15)
	assert.Zero(t, img.NRGBAAt(0, 0).A, "no photo reaches the corner")
	difference, count := 0.0, 0
	for y := size.Y/2 - 120; y < size.Y/2+120; y += 3 {
		for x := 40; x < size.X-40; x += 3 {
			want := world((float64(x)-float64(size.X-1)/2)/focalPx, (float64(y)-float64(size.Y-1)/2)/focalPx)
			got := img.NRGBAAt(x, y)
			for c, v := range []uint8{got.R, got.G, got.B} {
				difference += math.Abs(want[c] - float64(v))
				count++
			}
		}
	}
	assert.Less(t, difference/float64(count), 12.0, "every direction shows its color")

	cropped := options("cropped.jpg")
	cropped.Inputs, cropped.KeepGPS = photos, true
	require.NoError(t, Panorama(t.Context(), cropped))
	rect := seen(t, cropped.Output).Rect
	assert.Less(t, rect.Dy(), size.Y)
	assert.Greater(t, rect.Dx()*rect.Dy(), size.X*size.Y/2)
	tags := exiftool(t, "-a", "-s", "-n", cropped.Output)
	assert.Contains(t, tags, "X100")
	assert.Contains(t, tags, "GPSLatitude")
	assert.Contains(t, tags, "12:00:05", "information of the first photo by time")
	assert.NotContains(t, exiftool(t, "-a", "-s", whole.Output), "GPS")

	preview := options("whole.png")
	preview.Preview, preview.NoCrop = true, true
	before, err := os.ReadFile(whole.Output)
	require.NoError(t, err)
	previewed := filepath.Join(out, "whole-preview.jpg")
	require.NoError(t, os.WriteFile(previewed, []byte("the last preview"), 0o600))
	require.NoError(t, Panorama(t.Context(), preview))
	img = seen(t, previewed)
	assert.Equal(t, size, img.Rect.Size(), "these photos are too small to be reduced")
	assert.Greater(t, img.NRGBAAt(0, 0).G, uint8(240), "no photo reaches the corner")
	after, err := os.ReadFile(whole.Output)
	require.NoError(t, err)
	assert.Equal(t, before, after, "a preview leaves the result alone")

	small := options("small.webp")
	small.Size = compress.Size{Width: 300}
	exiftool(t, "-q", "-overwrite_original", "-CreateDate=", "-FocalLengthIn35mmFormat=", in) // must be guessed
	require.NoError(t, Panorama(t.Context(), small))
	assert.Equal(t, 300, seen(t, small.Output).Rect.Dx())
}

func TestPanoramaFailures(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "out.jpg")
	world := surroundings(1)
	for name, img := range map[string]image.Image{"a.png": shoot(world, 0), "b.png": shoot(world, 20), "odd.png": shoot(surroundings(9), 0), "plain.png": imaging.New(480, 360, color.White)} {
		require.NoError(t, os.WriteFile(filepath.Join(in, name), encodePNG(t, img), 0o600))
	}
	run := func(output string, names ...string) error {
		opts := PanoramaOptions{Output: output, Quality: 80, Workers: 2}
		for _, name := range names {
			opts.Inputs = append(opts.Inputs, filepath.Join(in, name))
		}
		return Panorama(t.Context(), opts)
	}
	err := run(out, "a.png", "odd.png", "b.png", "plain.png")
	require.ErrorContains(t, err, "no reliable overlap")
	assert.ErrorContains(t, err, "odd.png")
	assert.ErrorContains(t, err, "plain.png")
	assert.NotContains(t, err.Error(), "b.png")
	assert.ErrorContains(t, run(out, "a.png"), "at least 2 photos")
	assert.ErrorContains(t, run(out, "a.png", "missing.png"), "missing.png")
	assert.ErrorContains(t, run("out.gif", "a.png", "b.png"), "must be a file ending in")
	assert.ErrorContains(t, run(filepath.Join(in, "new.jpg"), ""), "outside the input folder")
	assert.ErrorContains(t, run(filepath.Join(in, "a.png"), "a.png", "b.png"), "is one of the photos")
	assert.NoFileExists(t, out)
	require.NoError(t, os.WriteFile(out, []byte("old"), 0o600))
	assert.ErrorContains(t, run(out, "a.png", "b.png"), "use --overwrite")

	bin := t.TempDir()
	path, err := exec.LookPath("exiftool")
	require.NoError(t, err)
	require.NoError(t, os.Symlink(path, filepath.Join(bin, "exiftool")))
	t.Setenv("PATH", bin)
	assert.ErrorContains(t, run(out, "a.png", "b.png"), "brew install uv")
}
