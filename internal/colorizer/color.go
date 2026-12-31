// Package colorizer parses CSS-like color notations.
package colorizer

import (
	"encoding/hex"
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

// Parse accepts an HTML color name, #RRGGBB, #RRGGBBAA, rgb(r, g, b) and
// rgba(r, g, b, a), with every component, including alpha, in 0-255.
func Parse(s string) (color.NRGBA, error) {
	var channels []uint8
	var err error
	if digits, ok := strings.CutPrefix(s, "#"); ok {
		channels, err = hex.DecodeString(digits)
		if err == nil && len(channels) != 3 && len(channels) != 4 {
			err = errors.New("want 6 or 8 hex digits")
		}
	} else if args, ok := cutFunc(s, "rgb("); ok {
		channels, err = parseChannels(args, 3)
	} else if args, ok := cutFunc(s, "rgba("); ok {
		channels, err = parseChannels(args, 4)
	} else if named, ok := colornames.Map[strings.ToLower(s)]; ok {
		return color.NRGBA(named), nil // every named color is opaque
	} else {
		err = errors.New("unknown color name")
	}
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid color %q: %w", s, err)
	}
	if len(channels) == 3 {
		channels = append(channels, 255)
	}
	return color.NRGBA{R: channels[0], G: channels[1], B: channels[2], A: channels[3]}, nil
}

func cutFunc(s, prefix string) (string, bool) {
	args, ok := strings.CutPrefix(s, prefix)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(args, ")")
}

func parseChannels(args string, want int) ([]uint8, error) {
	parts := strings.Split(args, ",")
	if len(parts) != want {
		return nil, fmt.Errorf("want %d components, got %d", want, len(parts))
	}
	channels := make([]uint8, 0, 4)
	for _, part := range parts {
		n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 8)
		if err != nil {
			return nil, err
		}
		channels = append(channels, uint8(n))
	}
	return channels, nil
}
