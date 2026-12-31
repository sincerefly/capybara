package style

import (
	"image"
	"image/color"

	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/render"
)

// Simple adds a uniform border.
type Simple struct {
	BorderWidth int
	BorderColor color.Color
}

func (s *Simple) Spec() Spec {
	return Spec{Name: "simple", Summary: "Style: add a uniform-width border to the image."}
}

func (s *Simple) BindFlags(flags *pflag.FlagSet) {
	bindBorderWidth(flags, &s.BorderWidth, 100)
	bindColor(flags, &s.BorderColor, "white", "specify border color")
}

func (s *Simple) Render(photo Photo) (image.Image, error) {
	size := photo.Image.Bounds().Size()
	border := s.BorderWidth
	return render.Canvas(size.X+2*border, size.Y+2*border, s.BorderColor, photo.Image, image.Pt(border, border)), nil
}
