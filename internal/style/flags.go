package style

import (
	"image/color"
	"log/slog"
	"strconv"

	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/colorizer"
)

const (
	minBorderWidth = 3
	maxBorderWidth = 2000
)

// borderWidth is a flag value clamped to the supported range.
type borderWidth int

func (w *borderWidth) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	fixed := min(max(n, minBorderWidth), maxBorderWidth)
	if fixed != n {
		slog.Warn("border width out of range", "width", n, "fixed", fixed)
	}
	*w = borderWidth(fixed)
	return nil
}

func (w *borderWidth) String() string { return strconv.Itoa(int(*w)) }
func (w *borderWidth) Type() string   { return "int" }

func bindBorderWidth(flags *pflag.FlagSet, target *int, value int) {
	*target = value
	flags.VarP((*borderWidth)(target), "width", "w", "specify border width")
}

// colorValue is a flag value accepting everything colorizer.Parse does.
type colorValue struct {
	target *color.Color
	text   string
}

func (c *colorValue) Set(s string) error {
	parsed, err := colorizer.Parse(s)
	if err != nil {
		return err
	}
	*c.target, c.text = parsed, s
	return nil
}

func (c *colorValue) String() string { return c.text }
func (c *colorValue) Type() string   { return "string" }

func bindColor(flags *pflag.FlagSet, target *color.Color, value, usage string) {
	c := &colorValue{target: target}
	if err := c.Set(value); err != nil {
		panic(err) // the default is a constant of the style
	}
	flags.VarP(c, "color", "c", usage)
}
