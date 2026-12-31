// Package assets provides the embedded fonts and camera maker logos.
package assets

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync"

	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
)

//go:embed font logo
var files embed.FS

// Font is the path of an embedded font.
type Font string

const (
	AlibabaPuHuiTiLight Font = "font/AlibabaPuHuiTi-3/AlibabaPuHuiTi-3-45-Light.ttf"
	AlibabaPuHuiTiBold  Font = "font/AlibabaPuHuiTi-3/AlibabaPuHuiTi-3-85-Bold.ttf"
	RobotoLight         Font = "font/Roboto/Roboto-Light.ttf"
	RobotoRegular       Font = "font/Roboto/Roboto-Regular.ttf"
	RobotoMedium        Font = "font/Roboto/Roboto-Medium.ttf"
	RobotoBold          Font = "font/Roboto/Roboto-Bold.ttf"
	Digital7            Font = "font/Digital-7/digital-7.ttf"
	Digital7Mono        Font = "font/Digital-7/digital-7-mono.ttf"
)

var parsedFonts sync.Map // Font -> func() (*truetype.Font, error)

// Face returns the font at the given size. The parsed font is shared, but the
// returned face must not be used concurrently.
func (f Font) Face(size float64) (font.Face, error) {
	parse, ok := parsedFonts.Load(f)
	if !ok {
		parse, _ = parsedFonts.LoadOrStore(f, sync.OnceValues(func() (*truetype.Font, error) {
			data, err := files.ReadFile(string(f))
			if err != nil {
				return nil, err
			}
			return truetype.Parse(data)
		}))
	}
	parsed, err := parse.(func() (*truetype.Font, error))()
	if err != nil {
		return nil, fmt.Errorf("load font %s: %w", f, err)
	}
	return truetype.NewFace(parsed, &truetype.Options{Size: size}), nil
}

// Logo returns the logo of a camera maker, or a blank one when it is unknown.
func Logo(maker string) (image.Image, error) {
	name := "empty"
	maker = strings.ToLower(maker)
	for _, known := range []string{"sony", "nikon", "fujifilm", "apple"} {
		if strings.Contains(maker, known) {
			name = known
			break
		}
	}
	data, err := files.ReadFile("logo/" + name + ".png")
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(data))
}
