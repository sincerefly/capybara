package style

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/exif"
)

var info = exif.Info{
	Make: "NIKON", Model: "NIKON Z 30", FocalLength35: "70 mm", Aperture: "4.0",
	ShutterSpeed: "1/800", ISO: "250", CreateDate: "2024:07:29 21:22:00",
}

func photo(width, height int, c color.Color) Photo {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return Photo{Image: img, Exif: info}
}

// setup binds and parses the flags of s, as the command line does.
func setup(t *testing.T, s Style, args ...string) Style {
	t.Helper()
	flags := pflag.NewFlagSet(s.Spec().Name, pflag.ContinueOnError)
	s.BindFlags(flags)
	require.NoError(t, flags.Parse(args))
	return s
}

func TestRenderSize(t *testing.T) {
	for _, tc := range []struct {
		name  string
		style Style
		args  []string
		want  image.Point
	}{
		{"simple", &Simple{}, []string{"-w", "10"}, image.Pt(620, 420)},
		{"text_bottom", &TextBottom{}, []string{"-w", "10", "--container-height", "90"}, image.Pt(620, 510)},
		{"melon ratio", &Melon{}, []string{"-w", "10"}, image.Pt(620, 458)},
		{"melon explicit height wins over ratio", &Melon{}, []string{"-w", "10", "--container-height", "90"}, image.Pt(620, 500)},
		{"melon zero ratio", &Melon{}, []string{"-w", "10", "--container-height-ratio", "0"}, image.Pt(620, 710)},
		{"pineapple", &Pineapple{}, nil, image.Pt(600, 400)},
		{"durian keeps the aspect ratio", &Durian{}, []string{"-w", "150"}, image.Pt(900, 600)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := setup(t, tc.style, tc.args...).Render(photo(600, 400, color.White))
			require.NoError(t, err)
			assert.Equal(t, tc.want, out.Bounds().Size())
		})
	}
}

func TestSimplePlacesPhotoInsideBorder(t *testing.T) {
	out, err := setup(t, &Simple{}, "-w", "10", "-c", "red").Render(photo(20, 20, color.White))
	require.NoError(t, err)
	red, white := color.RGBA{R: 255, A: 255}, color.RGBA{R: 255, G: 255, B: 255, A: 255}
	assert.Equal(t, red, out.At(9, 9))
	assert.Equal(t, white, out.At(10, 10))
	assert.Equal(t, white, out.At(29, 29))
	assert.Equal(t, red, out.At(30, 30))
}

func TestBorderWidthIsClamped(t *testing.T) {
	assert.Equal(t, minBorderWidth, setup(t, &Simple{}, "-w", "-5").(*Simple).BorderWidth)
	assert.Equal(t, maxBorderWidth, setup(t, &Simple{}, "-w", "9999").(*Simple).BorderWidth)
}

// inked returns the bounds of the pixels that differ from background.
func inked(img image.Image, background color.RGBA) image.Rectangle {
	var bounds image.Rectangle
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if img.At(x, y) != background {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}

func TestPineappleStampPosition(t *testing.T) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, tc := range []struct {
		name   string
		size   image.Point
		corner image.Rectangle // the stamp must stay in here
	}{
		{"landscape", image.Pt(1500, 1000), image.Rect(750, 800, 1500, 1000)},
		{"portrait", image.Pt(1000, 1500), image.Rect(0, 750, 200, 1500)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := setup(t, &Pineapple{}).Render(photo(tc.size.X, tc.size.Y, white))
			require.NoError(t, err)
			stamp := inked(out, white)
			assert.False(t, stamp.Empty())
			assert.True(t, stamp.In(tc.corner), "stamp at %v", stamp)
			if tc.name == "landscape" {
				assert.Less(t, stamp.Max.Y, tc.size.Y, "stamp is cut off")
			}
		})
	}
}

func TestTranslucentColorBlends(t *testing.T) {
	out, err := setup(t, &Pineapple{}, "-c", "rgba(0, 0, 0, 128)").Render(photo(1500, 1000, color.White))
	require.NoError(t, err)
	darkest := uint32(0xffff)
	for y := range 1000 {
		for x := range 1500 {
			r, _, _, _ := out.At(x, y).RGBA()
			darkest = min(darkest, r)
		}
	}
	assert.InDelta(t, 127, darkest>>8, 2)
}

func TestDatedStylesRejectMissingDate(t *testing.T) {
	undated := photo(60, 40, color.White)
	undated.Exif.CreateDate = ""
	for _, s := range []Style{&Melon{}, &Pineapple{}} {
		_, err := setup(t, s).Render(undated)
		assert.Error(t, err, s.Spec().Name)
	}
}

func TestMelonColumnsDoNotOverlap(t *testing.T) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	// gap returns the widest space between inked columns below the photo.
	gap := func(size image.Point, lens string) int {
		p := photo(size.X, size.Y, white)
		p.Exif.Make, p.Exif.LensModel = "", lens // no logo
		out, err := setup(t, &Melon{}, "-w", "20").Render(p)
		require.NoError(t, err)
		text := inked(out, white)
		require.False(t, text.Empty())
		assert.LessOrEqual(t, text.Max.X, out.Bounds().Dx()-20, "%s runs into the border", lens)
		widest, empty := 0, 0
		for x := text.Min.X; x < text.Max.X; x++ {
			empty++
			for y := text.Min.Y; y < text.Max.Y; y++ {
				if out.At(x, y) != white {
					empty = 0
					break
				}
			}
			widest = max(widest, empty)
		}
		return widest
	}
	const long = "NIKKOR Z DX 18-140mm f/3.5-6.3 VR"
	for _, size := range []image.Point{{1500, 1000}, {1000, 1500}, {3000, 4000}, {3712, 5568}} {
		for _, lens := range []string{"", long, long + " " + long} {
			assert.Greater(t, gap(size, lens), 90, "%v %q", size, lens)
		}
	}
}
