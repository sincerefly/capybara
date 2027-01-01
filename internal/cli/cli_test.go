package cli

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// workspace enters an empty directory holding input/a.png (4x4), isolated from the user's config.
func workspace(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	require.NoError(t, os.Mkdir("input", 0o755))
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 4, 4)), "input/a.png"))
}

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := newRootCommand(func() {})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs(args)
	err := root.ExecuteContext(t.Context())
	return out.String(), err
}

func outputWidth(t *testing.T) int {
	t.Helper()
	img, err := imaging.Open("output/a.png")
	require.NoError(t, err)
	return img.Bounds().Dx()
}

func TestOptionPrecedence(t *testing.T) {
	workspace(t)

	_, err := run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 204, outputWidth(t), "default")

	require.NoError(t, os.WriteFile("config.toml", []byte("width = 5\n"), 0o600))
	_, err = run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 14, outputWidth(t), "config file over default")

	t.Setenv("CAPYBARA_WIDTH", "6")
	_, err = run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 16, outputWidth(t), "environment over config file")

	_, err = run(t, "style", "simple", "--overwrite", "-w", "7")
	require.NoError(t, err)
	assert.Equal(t, 18, outputWidth(t), "flag over environment")
}

func TestInvalidInvocations(t *testing.T) {
	workspace(t)
	for _, args := range [][]string{
		{"style", "nope"},
		{"style", "simple", "--color", "nocolor"},
		{"style", "simple", "--input", "missing"},
	} {
		_, err := run(t, args...)
		assert.Error(t, err, args)
	}

	t.Setenv("CAPYBARA_COLOR", "nocolor")
	_, err := run(t, "style", "simple")
	assert.ErrorContains(t, err, "color", "invalid environment value")

	require.NoError(t, os.WriteFile("config.toml", []byte("width = = 5"), 0o600))
	_, err = run(t, "style", "simple", "--color", "red")
	assert.ErrorContains(t, err, "read config.toml: ")
}

func TestOnlyConfigTOMLIsRead(t *testing.T) {
	workspace(t)
	require.NoError(t, os.Mkdir("home", 0o755))
	for _, name := range []string{"config.json", "config.yml", "config", "home/config.json"} { // of other programs
		require.NoError(t, os.WriteFile(name, []byte(`{"width": 9}`), 0o600))
	}
	_, err := run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 204, outputWidth(t), "default")

	require.NoError(t, os.WriteFile("home/config.toml", []byte("width = 5"), 0o600))
	_, err = run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 14, outputWidth(t), "home directory")

	require.NoError(t, os.WriteFile("config.toml", []byte("width = 6"), 0o600))
	_, err = run(t, "style", "simple", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 16, outputWidth(t), "working directory over home directory")

	require.NoError(t, os.WriteFile("config.toml", []byte("{}"), 0o600))
	_, err = run(t, "style", "simple", "--overwrite")
	assert.ErrorContains(t, err, "read config.toml: ")
}

func TestStarTrailOptions(t *testing.T) {
	workspace(t)
	_, err := run(t, "startrail")
	require.NoError(t, err)
	assert.FileExists(t, "startrail.jpg", "default")

	// Top-level options belong to the styles, whose output is a folder.
	config := "output = \"folder\"\n[startrail]\noutput = \"file.png\"\n"
	require.NoError(t, os.WriteFile("config.toml", []byte(config), 0o600))
	t.Setenv("CAPYBARA_OUTPUT", "folder")
	_, err = run(t, "startrail")
	require.NoError(t, err)
	assert.FileExists(t, "file.png", "config table")

	t.Setenv("CAPYBARA_STARTRAIL_OUTPUT", "env.png")
	_, err = run(t, "startrail")
	require.NoError(t, err)
	assert.FileExists(t, "env.png", "environment over config file")

	_, err = run(t, "startrail", "-o", "flag.png")
	require.NoError(t, err)
	assert.FileExists(t, "flag.png", "flag over environment")

	t.Setenv("CAPYBARA_STARTRAIL_DECAY", "1.5")
	_, err = run(t, "startrail")
	assert.ErrorContains(t, err, "decay")
}

func TestCompressOptions(t *testing.T) {
	workspace(t)
	config := "output = \"bordered\"\n[compress]\noutput = \"small\"\nquality = 90\n"
	require.NoError(t, os.WriteFile("config.toml", []byte(config), 0o600))
	for _, args := range [][]string{{"compress"}, {"compress", "--lossless"}} {
		_, err := run(t, args...)
		require.NoError(t, err)
		assert.FileExists(t, "small/a.png", args)
		require.NoError(t, os.RemoveAll("small"))
	}

	t.Setenv("CAPYBARA_COMPRESS_QUALITY", "101")
	_, err := run(t, "compress")
	assert.ErrorContains(t, err, "quality")
}

func TestCompressAndStyleTakePhotos(t *testing.T) {
	workspace(t)
	require.NoError(t, os.Mkdir("more", 0o755))
	for _, name := range []string{"b.png", "more/c.png"} {
		require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 4, 4)), name))
	}
	for _, args := range [][]string{{"compress"}, {"style", "simple"}} {
		_, err := run(t, append(args, "b.png", "more", "-o", args[0])...)
		require.NoError(t, err)
		assert.FileExists(t, args[0]+"/b.png")
		assert.FileExists(t, args[0]+"/c.png")
		assert.NoFileExists(t, args[0]+"/a.png", "photos given replace the default folder")
	}
}

func TestRotateOptions(t *testing.T) {
	workspace(t)
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 4, 2)), "b.png"))
	for _, args := range [][]string{{"rotate"}, {"rotate", "--auto", "--by", "90"}, {"rotate", "--by", "45"}, {"rotate", "--by", "90", "missing.jpg"}} {
		_, err := run(t, args...)
		assert.Error(t, err, args)
	}
	assert.NoDirExists(t, "output")

	_, err := run(t, "rotate", "b.png", "--by", "-90")
	require.NoError(t, err)
	img, err := imaging.Open("output/b.png")
	require.NoError(t, err)
	assert.Equal(t, image.Pt(2, 4), img.Bounds().Size())
	assert.NoFileExists(t, "output/a.png", "photos given replace the default folder")

	_, err = run(t, "rotate", "--auto")
	require.NoError(t, err)
	assert.FileExists(t, "output/a.png")
}

func TestFlipOptions(t *testing.T) {
	workspace(t)
	red, blue := color.NRGBA{200, 0, 0, 255}, color.NRGBA{0, 0, 200, 255}
	img := imaging.New(4, 2, blue)
	img.Set(0, 0, red)
	require.NoError(t, imaging.Save(img, "input/a.png"))
	for _, args := range [][]string{{"flip"}, {"flip", "--horizontal", "--vertical"}} {
		_, err := run(t, args...)
		assert.ErrorContains(t, err, "either --horizontal or --vertical", args)
	}
	for flag, corner := range map[string]image.Point{"--horizontal": {3, 0}, "--vertical": {0, 1}} {
		_, err := run(t, "flip", flag, "--overwrite")
		require.NoError(t, err)
		got, err := imaging.Open("output/a.png")
		require.NoError(t, err)
		assert.Equal(t, red, color.NRGBAModel.Convert(got.At(corner.X, corner.Y)), flag)
	}
}

func TestResizeOptions(t *testing.T) {
	workspace(t)
	for _, args := range [][]string{
		{"resize"}, {"resize", "--scale", "50"}, {"resize", "--scale", "50%", "--width", "2"}, {"resize", "--width", "-2"},
		{"convert", "--to", "webp", "--scale", "none"},
	} {
		_, err := run(t, args...)
		assert.Error(t, err, args)
	}
	assert.NoDirExists(t, "output")

	require.NoError(t, os.WriteFile("config.toml", []byte("[resize]\nscale = \"50%\"\n"), 0o600))
	_, err := run(t, "resize")
	require.NoError(t, err)
	assert.Equal(t, 2, outputWidth(t))
	t.Setenv("CAPYBARA_RESIZE_SCALE", "0.75")
	_, err = run(t, "resize", "input/a.png", "--overwrite")
	require.NoError(t, err)
	assert.Equal(t, 3, outputWidth(t))
}

func TestVersion(t *testing.T) {
	version = "v1.2.3"
	t.Cleanup(func() { version = "" })
	for _, arg := range []string{"version", "--version", "-v"} {
		out, err := run(t, arg)
		require.NoError(t, err)
		assert.Contains(t, out, "capybara v1.2.3 (", arg)
	}
}

func TestKeepGPS(t *testing.T) {
	workspace(t)
	output, err := exec.Command("exiftool", "-overwrite_original", "-GPSLatitude=1", "-GPSLatitudeRef=N", "input/a.png").CombinedOutput()
	require.NoError(t, err, string(output))

	for _, test := range []struct {
		output string
		args   []string
	}{
		{"output/a.png", []string{"style", "simple"}},
		{"startrail.jpg", []string{"startrail"}},
		{"small/a.png", []string{"compress", "-o", "small"}},
		{"converted/a.webp", []string{"convert", "-o", "converted", "--to", "webp"}},
		{"resized/a.png", []string{"resize", "-o", "resized", "--scale", "50%"}},
		{"turned/a.png", []string{"rotate", "-o", "turned", "--by", "90"}},
		{"flipped/a.png", []string{"flip", "-o", "flipped", "--vertical"}},
	} {
		location := func(args ...string) string {
			_, err := run(t, append(test.args, args...)...)
			require.NoError(t, err)
			out, err := exec.Command("exiftool", "-a", "-gps*", test.output).Output()
			require.NoError(t, err)
			return string(out)
		}
		assert.Empty(t, location(), test.output)
		assert.Contains(t, location("--keep-gps", "--overwrite"), "GPS Latitude", test.output)
	}
}
