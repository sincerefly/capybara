package style

import (
	"image"
	"image/color"

	"github.com/fogleman/gg"
	"github.com/spf13/pflag"
	"golang.org/x/image/colornames"

	"github.com/sincerefly/capybara/internal/assets"
	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/render"
)

const maxFontSize = 150

// TextBottom adds a border with the camera and exposure centered below the photo.
type TextBottom struct {
	BorderWidth     int
	BorderColor     color.Color
	ContainerHeight uint
	WithoutSubtitle bool
}

func (s *TextBottom) Spec() Spec {
	return Spec{Name: "text_bottom", Summary: "Style: Footer text, with photo exif", NeedsExif: true}
}

func (s *TextBottom) BindFlags(flags *pflag.FlagSet) {
	bindBorderWidth(flags, &s.BorderWidth, 100)
	bindColor(flags, &s.BorderColor, "white", "specify border color")
	flags.UintVar(&s.ContainerHeight, "container-height", 300, "bottom text container height")
	flags.BoolVar(&s.WithoutSubtitle, "without-subtitle", false, "without subtitle")
}

func (s *TextBottom) Render(photo Photo) (image.Image, error) {
	size := photo.Image.Bounds().Size()
	border, container := s.BorderWidth, int(s.ContainerHeight)
	width, height := size.X+2*border, size.Y+2*border+container
	canvas := render.Canvas(width, height, s.BorderColor, photo.Image, image.Pt(border, border))

	centerY := float64(2*border + size.Y + container/2)
	if !s.WithoutSubtitle {
		centerY -= float64(container / 10)
	}
	err := caption{
		centerX:    float64(width / 2),
		centerY:    centerY,
		fontSize:   min(float64(container/3), maxFontSize),
		textColor:  color.Black,
		modelColor: colornames.Red,
		makeFont:   assets.AlibabaPuHuiTiBold,
		subColor:   colornames.Gray,
		noSubtitle: s.WithoutSubtitle,
	}.draw(gg.NewContextForRGBA(canvas), photo.Exif)
	return canvas, err
}

// caption is the centered "Shot on <model> <make>" title with the exposure below.
type caption struct {
	centerX, centerY                float64
	fontSize                        float64
	textColor, modelColor, subColor color.Color
	makeFont                        assets.Font
	noSubtitle                      bool
}

func (c caption) draw(dc *gg.Context, info exif.Info) error {
	titleHeight, err := render.DrawRow(dc, c.centerX, c.centerY,
		render.Text{Content: "Shot on", Font: assets.AlibabaPuHuiTiLight, Size: c.fontSize, Color: c.textColor},
		render.Text{Content: info.Model, Font: assets.AlibabaPuHuiTiBold, Size: c.fontSize, Color: c.modelColor},
		render.Text{Content: info.Make, Font: c.makeFont, Size: c.fontSize, Color: c.textColor},
	)
	if err != nil || c.noSubtitle {
		return err
	}
	_, err = render.DrawRow(dc, c.centerX, c.centerY+titleHeight*1.2,
		render.Text{Content: info.Exposure(), Font: assets.AlibabaPuHuiTiLight, Size: c.fontSize * 0.8, Color: c.subColor},
	)
	return err
}
