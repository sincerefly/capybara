package style

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strconv"

	"github.com/disintegration/imaging"
	"github.com/fogleman/gg"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/assets"
	"github.com/sincerefly/capybara/internal/render"
)

// Melon adds a border with the maker logo, lens and exposure below the photo.
type Melon struct {
	BorderWidth     int
	BorderColor     color.Color
	ContainerHeight ContainerHeight
}

// ContainerHeight is Ratio of the photo height, unless Fixed is explicitly set or Ratio is zero.
type ContainerHeight struct {
	Fixed    uint
	Explicit bool
	Ratio    float64
}

func (h *ContainerHeight) Set(s string) error {
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		return err
	}
	h.Fixed, h.Explicit = uint(n), true
	return nil
}

func (h *ContainerHeight) String() string { return strconv.FormatUint(uint64(h.Fixed), 10) }
func (h *ContainerHeight) Type() string   { return "uint" }

func (h *ContainerHeight) pixels(photoHeight int) int {
	if h.Explicit || h.Ratio == 0 {
		return int(h.Fixed)
	}
	return max(0, int(float64(photoHeight)*h.Ratio))
}

func (s *Melon) Spec() Spec {
	return Spec{Name: "melon", Summary: "Style: logo left, no padding", NeedsExif: true}
}

func (s *Melon) BindFlags(flags *pflag.FlagSet) {
	bindBorderWidth(flags, &s.BorderWidth, 100)
	bindColor(flags, &s.BorderColor, "white", "specify border color")
	s.ContainerHeight.Fixed = 300
	flags.Var(&s.ContainerHeight, "container-height", "bottom logo container height")
	flags.Float64Var(&s.ContainerHeight.Ratio, "container-height-ratio", 0.12, "bottom logo container height, image based height")

	const unused = "without-subtitle"
	flags.Bool(unused, false, "without subtitle")
	_ = flags.MarkDeprecated(unused, "it has no effect on this style")
}

func (s *Melon) Render(photo Photo) (image.Image, error) {
	const textMargin = 50

	taken, err := photo.Exif.Taken()
	if err != nil {
		return nil, err
	}
	logo, err := assets.Logo(photo.Exif.Make)
	if err != nil {
		return nil, fmt.Errorf("load logo: %w", err)
	}

	size := photo.Image.Bounds().Size()
	border, container := s.BorderWidth, s.ContainerHeight.pixels(size.Y)
	width, containerTop := size.X+2*border, size.Y+border
	canvas := render.Canvas(width, containerTop+container, s.BorderColor, photo.Image, image.Pt(border, border))
	logo = imaging.Resize(logo, 0, container, imaging.Lanczos)
	render.Place(canvas, logo, image.Pt(border, containerTop), draw.Over)

	fontSize := min(float64(container/5), maxFontSize)
	text := func(content string, font assets.Font) render.Text {
		return render.Text{Content: content, Font: font, Size: fontSize, Color: color.Black}
	}
	lens := photo.Exif.LensModel
	if lens == "" {
		lens = "Built-in Lens " + photo.Exif.FocalLength35
	}
	exposure := text(photo.Exif.Exposure(), assets.AlibabaPuHuiTiBold)

	dc := gg.NewContextForRGBA(canvas)
	exposureWidth, _, err := exposure.Measure(dc)
	if err != nil {
		return nil, err
	}
	left := float64(border + logo.Bounds().Dx() + textMargin)
	right := float64(width-border-textMargin) - exposureWidth
	top := float64(containerTop+container/4) + fontSize
	bottom := float64(containerTop + container/4*3)

	for _, line := range []struct {
		render.Text
		x, y float64
	}{
		{text(lens, assets.AlibabaPuHuiTiBold), left, top},
		{text(photo.Exif.Model, assets.AlibabaPuHuiTiLight), left, bottom},
		{exposure, right, top},
		{text(taken.Format("2006-01-02 15:04:05"), assets.AlibabaPuHuiTiLight), right, bottom},
	} {
		if err := line.Draw(dc, line.x, line.y); err != nil {
			return nil, err
		}
	}
	return canvas, nil
}
