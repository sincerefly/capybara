// Package render holds the drawing primitives shared by the styles.
package render

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/fogleman/gg"

	"github.com/sincerefly/capybara/internal/assets"
)

// Canvas returns a width×height image filled with background, with img placed at the given point.
func Canvas(width, height int, background color.Color, img image.Image, at image.Point) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Rect, image.NewUniform(background), image.Point{}, draw.Src)
	Place(canvas, img, at, draw.Src)
	return canvas
}

// Place draws img onto canvas with its top-left corner at the given point.
func Place(canvas *image.RGBA, img image.Image, at image.Point, op draw.Op) {
	bounds := img.Bounds()
	draw.Draw(canvas, bounds.Sub(bounds.Min).Add(at), img, bounds.Min, op)
}

// Text is a run of text in a single font, size and color.
type Text struct {
	Content string
	Font    assets.Font
	Size    float64
	Color   color.Color
}

// Draw draws the text with the left end of its baseline at x, y.
func (t Text) Draw(dc *gg.Context, x, y float64) error {
	if err := t.selectFont(dc); err != nil {
		return err
	}
	dc.SetColor(t.Color)
	dc.DrawString(t.Content, x, y)
	return nil
}

// Measure returns the width and line height of the text.
func (t Text) Measure(dc *gg.Context) (width, height float64, err error) {
	if err := t.selectFont(dc); err != nil {
		return 0, 0, err
	}
	width, height = dc.MeasureString(t.Content)
	return width, height, nil
}

func (t Text) selectFont(dc *gg.Context) error {
	face, err := t.Font.Face(t.Size)
	if err != nil {
		return err
	}
	dc.SetFontFace(face)
	return nil
}

// DrawRow draws texts side by side, separated by spaces, with the row centered
// on centerX and its baseline half a line above centerY. It returns the row height.
func DrawRow(dc *gg.Context, centerX, centerY float64, texts ...Text) (float64, error) {
	offsets := make([]float64, len(texts))
	var next, rowWidth, rowHeight float64
	for i, t := range texts {
		width, height, err := t.Measure(dc)
		if err != nil {
			return 0, err
		}
		space, _ := dc.MeasureString(" ")
		offsets[i] = next
		next += width + space
		if i > 0 {
			rowWidth += space
		}
		rowWidth += width
		rowHeight = max(rowHeight, height)
	}
	for i, t := range texts {
		if err := t.Draw(dc, centerX-rowWidth/2+offsets[i], centerY-rowHeight/2); err != nil {
			return 0, err
		}
	}
	return rowHeight, nil
}

// DrawRounded draws img at x, y with rounded corners.
func DrawRounded(dc *gg.Context, img image.Image, x, y int, radius float64) {
	size := img.Bounds().Size()
	left, top := float64(x), float64(y)
	right, bottom := left+float64(size.X), top+float64(size.Y)
	radius = min(radius, float64(size.X)/2, float64(size.Y)/2)

	dc.MoveTo(left+radius, top)
	dc.LineTo(right-radius, top)
	dc.QuadraticTo(right, top, right, top+radius)
	dc.LineTo(right, bottom-radius)
	dc.QuadraticTo(right, bottom, right-radius, bottom)
	dc.LineTo(left+radius, bottom)
	dc.QuadraticTo(left, bottom, left, bottom-radius)
	dc.LineTo(left, top+radius)
	dc.QuadraticTo(left, top, left+radius, top)
	dc.ClosePath()
	dc.Clip()
	dc.DrawImage(img, x, y)
	dc.ResetClip()
}
