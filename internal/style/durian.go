package style

import (
	"image"
	"image/color"
	"math"

	"github.com/disintegration/imaging"
	"github.com/fogleman/gg"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/assets"
	"github.com/sincerefly/capybara/internal/render"
)

const (
	durianBlur   = 80  // blur radius of the background, in output pixels
	durianShrink = 8   // the background is blurred at 1/8 scale, which looks the same and is far cheaper
	durianCorner = 150 // corner radius of the photo
)

// Durian places the photo on a blurred enlargement of itself.
type Durian struct {
	BorderWidth     int
	WithoutSubtitle bool
}

func (s *Durian) Spec() Spec {
	return Spec{Name: "durian", Summary: "Style: Gaussian blur background", NeedsExif: true}
}

func (s *Durian) BindFlags(flags *pflag.FlagSet) {
	bindBorderWidth(flags, &s.BorderWidth, 500)
	flags.BoolVar(&s.WithoutSubtitle, "without-subtitle", false, "without subtitle")
}

func (s *Durian) Render(photo Photo) (image.Image, error) {
	size := photo.Image.Bounds().Size()
	width := size.X + 2*s.BorderWidth
	height := max(1, int(math.Round(float64(width)*float64(size.Y)/float64(size.X))))
	margin := height - size.Y

	canvas := render.Canvas(width, height, color.Transparent, blurred(photo.Image, width, height), image.Point{})
	dc := gg.NewContextForRGBA(canvas)
	render.DrawRounded(dc, photo.Image, s.BorderWidth, margin/3, durianCorner)

	err := caption{
		centerX:    float64(width / 2),
		centerY:    float64(margin/3*2 + size.Y),
		fontSize:   min(float64(margin/6), maxFontSize),
		textColor:  color.White,
		modelColor: color.White,
		makeFont:   assets.AlibabaPuHuiTiLight,
		subColor:   color.White,
		noSubtitle: s.WithoutSubtitle,
	}.draw(dc, photo.Exif)
	return canvas, err
}

func blurred(img image.Image, width, height int) image.Image {
	small := imaging.Resize(img, max(1, width/durianShrink), max(1, height/durianShrink), imaging.Box)
	return imaging.Resize(imaging.Blur(small, durianBlur/durianShrink), width, height, imaging.CatmullRom)
}
