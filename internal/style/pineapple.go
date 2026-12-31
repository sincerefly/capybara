package style

import (
	"image"
	"image/color"

	"github.com/fogleman/gg"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/assets"
	"github.com/sincerefly/capybara/internal/render"
)

// Pineapple stamps the date onto the photo like a film camera.
type Pineapple struct {
	FontColor color.Color
}

func (s *Pineapple) Spec() Spec {
	return Spec{Name: "pineapple", Summary: "Style: retro style film time", NeedsExif: true}
}

func (s *Pineapple) BindFlags(flags *pflag.FlagSet) {
	bindColor(flags, &s.FontColor, "rgba(255, 140, 0, 230)", "specify font color")
}

func (s *Pineapple) Render(photo Photo) (image.Image, error) {
	taken, err := photo.Exif.Taken()
	if err != nil {
		return nil, err
	}
	size := photo.Image.Bounds().Size()
	stamp := render.Text{
		Content: taken.Format("'06 01 02 15:04"),
		Font:    assets.Digital7Mono,
		Size:    float64(size.Y) / 25,
		Color:   s.FontColor,
	}

	canvas := render.Canvas(size.X, size.Y, color.White, photo.Image, image.Point{})
	dc := gg.NewContextForRGBA(canvas)
	textWidth, textHeight, err := stamp.Measure(dc)
	if err != nil {
		return nil, err
	}

	if size.Y > size.X { // portrait: the camera was turned, so the stamp runs along the long side
		dc.Translate(float64(size.X/2), float64(size.Y/2))
		dc.Rotate(gg.Radians(90))
		dc.Translate(-float64(size.Y/2), -float64(size.X/2))
		return canvas, stamp.Draw(dc, float64(size.Y)-textWidth-200, float64(size.X)-textHeight)
	}
	// The baseline sits 50px below the margin, but always inside small photos.
	bottom := max(stamp.Size-50, stamp.Size/3)
	return canvas, stamp.Draw(dc, float64(size.X)-textWidth-stamp.Size, float64(size.Y)-bottom)
}
