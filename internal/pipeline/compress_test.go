package pipeline

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scene draws a smooth picture with some detail, as in a photo.
func scene(img draw.Image) {
	b := img.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			wave := 60 * math.Sin(float64(x*y)/900)
			img.Set(x, y, color.NRGBA{uint8(x%128 + 60), uint8(120 + wave), uint8(y%128 + 40), 255})
		}
	}
}

func encodeJPEG(t *testing.T, img image.Image, quality int) []byte {
	t.Helper()
	var data bytes.Buffer
	require.NoError(t, jpeg.Encode(&data, img, &jpeg.Options{Quality: quality}))
	return data.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&data, img))
	return data.Bytes()
}

func exiftool(t *testing.T, args ...string) string {
	t.Helper()
	output, err := exec.Command("exiftool", args...).CombinedOutput()
	require.NoError(t, err, string(output))
	return string(output)
}

func pixels(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	// As stored: neither turned nor converted.
	img, err := imaging.Open(path, imaging.AutoOrientation(false), imaging.ColorSpace(imaging.NO_CHANGE_OF_COLORSPACE))
	require.NoError(t, err)
	return imaging.Clone(img)
}

func meanDifference(a, b *image.NRGBA) float64 {
	total := 0
	for i := range a.Pix {
		total += max(int(a.Pix[i])-int(b.Pix[i]), int(b.Pix[i])-int(a.Pix[i]))
	}
	return float64(total) / float64(len(a.Pix))
}

func compressOptions(in, out string) CompressOptions {
	return CompressOptions{Input: in, Output: out, Quality: 80, Workers: 4}
}

func TestCompress(t *testing.T) {
	in := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	scene(img)
	photo := encodeJPEG(t, img, 97)
	photo = slices.Concat(photo[:2], iccSegment(t, "../../input/iphone11.jpg"), photo[2:])
	names := []string{"a.JPG", "sub/b.jpeg", "-c %d.png"}
	for _, name := range names {
		path := filepath.Join(in, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		data := photo
		if filepath.Ext(name) == ".png" {
			data = encodePNG(t, img)
		}
		require.NoError(t, os.WriteFile(path, data, 0o600))
		exiftool(t, "-q", "-overwrite_original", "-Model=X100", "-Orientation#=6", "-EXIF:SerialNumber=123",
			"-GPSLatitude=1", "-GPSLatitudeRef=N", "-XMP-exif:GPSLatitude=1", path)
	}

	for _, lossless := range []bool{false, true} {
		for _, keepGPS := range []bool{false, true} {
			out := t.TempDir()
			opts := compressOptions(in, out)
			opts.Lossless, opts.KeepGPS = lossless, keepGPS
			require.NoError(t, Compress(t.Context(), opts))
			for _, name := range names {
				source, target := filepath.Join(in, name), filepath.Join(out, name)
				before, err := os.Stat(source)
				require.NoError(t, err)
				after, err := os.Stat(target)
				require.NoError(t, err)
				assert.Less(t, after.Size(), before.Size(), name)

				a, b := pixels(t, source), pixels(t, target)
				require.Equal(t, a.Rect, b.Rect, name)
				if lossless {
					assert.Equal(t, a.Pix, b.Pix, name)
				} else {
					assert.Less(t, meanDifference(a, b), 6.0, name)
				}

				tags := exiftool(t, "-a", "-s", "-n", target)
				assert.Regexp(t, `(?m)^Model +: X100$`, tags, name)
				assert.Regexp(t, `(?m)^Orientation +: 6$`, tags, name)
				assert.NotContains(t, tags, "SerialNumber", name)
				if filepath.Ext(name) != ".png" {
					assert.Contains(t, tags, "Display P3", name)
				}
				if keepGPS {
					assert.Contains(t, tags, "GPSLatitude", name)
				} else {
					assert.NotContains(t, tags, "GPS", name)
				}
			}
		}
	}
}

func TestCompressKeepsPhotosThatCannotGetSmaller(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	scene(img)
	first := filepath.Join(t.TempDir(), "in")
	require.NoError(t, os.MkdirAll(first, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(first, "a.jpg"), encodeJPEG(t, img, 90), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(first, "b.png"), encodePNG(t, img), 0o600))
	opts := compressOptions(first, in)
	opts.Lossless = true
	require.NoError(t, Compress(t.Context(), opts))

	for _, name := range []string{"a.jpg", "b.png"} { // a location must not survive in the copy
		exiftool(t, "-q", "-overwrite_original", "-XMP-exif:GPSLatitude=1", filepath.Join(in, name))
	}
	opts = compressOptions(in, out)
	opts.Lossless = true
	require.NoError(t, Compress(t.Context(), opts))
	for _, name := range []string{"a.jpg", "b.png"} {
		before, err := os.Stat(filepath.Join(in, name))
		require.NoError(t, err)
		after, err := os.Stat(filepath.Join(out, name))
		require.NoError(t, err)
		assert.LessOrEqual(t, after.Size(), before.Size(), name)
		assert.Equal(t, pixels(t, filepath.Join(in, name)).Pix, pixels(t, filepath.Join(out, name)).Pix, name)
		assert.NotContains(t, exiftool(t, "-s", filepath.Join(out, name)), "GPS", name)
	}
}

// slimdeer damages these while reporting success.
func TestLossyRejectsPhotosItWouldDamage(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	scene(img)
	scans, plain := filepath.Join(t.TempDir(), "scans"), filepath.Join(t.TempDir(), "a.jpg")
	require.NoError(t, os.WriteFile(scans, []byte("0;\n1;\n2;\n"), 0o600))
	require.NoError(t, os.WriteFile(plain, encodeJPEG(t, img, 95), 0o600))
	output, err := exec.Command("jpegtran", "-scans", scans, "-outfile", filepath.Join(in, "scans.jpg"), plain).CombinedOutput()
	require.NoError(t, err, string(output))

	gray := image.NewGray(img.Rect)
	scene(gray)
	data := encodePNG(t, gray)
	const headerEnd = 8 + 25 // signature, IHDR
	profile := append([]byte("iCCPgray\x00\x00"), "not checked"...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(profile)-4))
	chunk = append(chunk, profile...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(profile))
	require.NoError(t, os.WriteFile(filepath.Join(in, "gray.png"), slices.Concat(data[:headerEnd], chunk, data[headerEnd:]), 0o600))

	// Ordinary relatives are fine.
	require.NoError(t, os.WriteFile(filepath.Join(in, "ok-gray.png"), data, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "ok-gray.jpg"), encodeJPEG(t, gray, 95), 0o600))
	progressive := exec.Command("jpegtran", "-progressive", "-outfile", filepath.Join(in, "ok-progressive.jpg"), plain)
	require.NoError(t, progressive.Run())

	err = Compress(t.Context(), compressOptions(in, out))
	assert.ErrorContains(t, err, "scans.jpg: JPEG with colors in separate scans is not supported; use --lossless")
	assert.ErrorContains(t, err, "gray.png: grayscale PNG with a color profile is not supported; use --lossless")
	entries, err := os.ReadDir(out)
	require.NoError(t, err)
	var saved []string
	for _, entry := range entries {
		saved = append(saved, entry.Name())
	}
	assert.Equal(t, []string{"ok-gray.jpg", "ok-gray.png", "ok-progressive.jpg"}, saved)

	opts := compressOptions(in, out)
	opts.Lossless = true
	require.NoError(t, os.Remove(filepath.Join(in, "gray.png"))) // its profile is not a real one
	require.NoError(t, Compress(t.Context(), opts))
	assert.Equal(t, pixels(t, plain).Pix, pixels(t, filepath.Join(out, "scans.jpg")).Pix)
}

func TestCompressFailures(t *testing.T) {
	in := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 20))
	scene(img)
	require.NoError(t, os.WriteFile(filepath.Join(in, "a.png"), encodePNG(t, img), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "bad.png"), []byte("bad"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(in, "bad.jpg"), []byte("bad"), 0o600))

	for _, lossless := range []bool{false, true} {
		out := t.TempDir()
		opts := compressOptions(in, out)
		opts.Lossless = lossless
		err := Compress(t.Context(), opts)
		assert.ErrorContains(t, err, "bad.png")
		assert.ErrorContains(t, err, "bad.jpg")
		assert.FileExists(t, filepath.Join(out, "a.png"), "others continue")
		assert.NoFileExists(t, filepath.Join(out, "bad.png"))
		assert.NoFileExists(t, filepath.Join(out, "bad.jpg"))
	}

	for _, out := range []string{in, filepath.Join(in, "new/folder")} {
		assert.ErrorContains(t, Compress(t.Context(), compressOptions(in, out)), "outside the input folder")
	}
	for _, quality := range []float64{-1, 101, math.NaN()} {
		opts := compressOptions(in, t.TempDir())
		opts.Quality = quality
		assert.ErrorContains(t, Compress(t.Context(), opts), "quality")
	}

	// Only exiftool is installed.
	bin := t.TempDir()
	path, err := exec.LookPath("exiftool")
	require.NoError(t, err)
	require.NoError(t, os.Symlink(path, filepath.Join(bin, "exiftool")))
	t.Setenv("PATH", bin)
	opts := compressOptions(in, filepath.Join(t.TempDir(), "out"))
	assert.ErrorContains(t, Compress(t.Context(), opts), "brew install heydeer/tap/slimdeer")
	opts.Lossless = true
	err = Compress(t.Context(), opts)
	assert.ErrorContains(t, err, "brew install jpeg-turbo")
	assert.ErrorContains(t, err, "brew install oxipng")
	assert.NoDirExists(t, opts.Output)
}
