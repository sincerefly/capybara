package pipeline

import (
	"image"
	"runtime"
	"sync"

	"github.com/kovidgoyal/imaging"
	"github.com/kovidgoyal/imaging/prism/meta/icc"
)

// open loads a photo upright and in sRGB.
//
// It returns what imaging.Open does, but converts photos with an RGB profile,
// such as the Display P3 of iPhones, several times faster.
func open(path string) (image.Image, error) {
	photo, err := imaging.OpenAll(path, imaging.ColorSpace(imaging.NO_CHANGE_OF_COLORSPACE))
	if err != nil {
		return nil, err
	}
	if photo.Metadata.CICP.IsSet {
		return imaging.Open(path) // goes before the profile
	}
	profile, err := photo.Metadata.ICCProfile()
	if err != nil {
		return nil, err
	}
	if profile == nil || profile.IsSRGB() {
		return photo.SingleFrame(), nil
	}
	if profile.Header.DataColorSpace != icc.ColorSpaceRGB || !isSimple(photo.SingleFrame()) {
		return imaging.Open(path)
	}
	// The settings are the defaults of imaging.Open.
	pipeline, err := profile.CreateTransformerToSRGB(imaging.Relative, true, 3, true, true, true)
	if err != nil {
		return nil, err
	}
	img := imaging.Clone(photo.SingleFrame())
	convertColors(img, pipeline.Transform)
	return img, nil
}

// isSimple reports whether img has 8 bits per color, like all JPEGs and most PNGs.
func isSimple(img image.Image) bool {
	switch img.(type) {
	case *image.YCbCr, *image.NRGBA, *imaging.NRGB:
		return true
	}
	return false
}

// convertColors applies transform, which takes and returns values from 0 to 1,
// to the color of every pixel.
//
// A photo has far fewer colors than pixels, and transform is slow, so recent
// results are kept in a table small enough for the CPU cache.
func convertColors(img *image.NRGBA, transform func(r, g, b float64) (float64, float64, float64)) {
	const bits = 16
	type entry struct {
		key     uint32 // color, plus 1<<24 to differ from an empty entry
		r, g, b uint8
	}
	convertRows := func(pix []uint8) {
		recent := make([]entry, 1<<bits)
		for i := 0; i+4 <= len(pix); i += 4 {
			p := pix[i : i+4 : i+4]
			key := 1<<24 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
			e := &recent[key*0x9E3779B1>>(32-bits)] // Fibonacci hashing
			if e.key != key {
				r, g, b := transform(float64(p[0])/255, float64(p[1])/255, float64(p[2])/255)
				*e = entry{key, to8Bits(r), to8Bits(g), to8Bits(b)}
			}
			p[0], p[1], p[2] = e.r, e.g, e.b
		}
	}

	height := img.Rect.Dy()
	workers := min(runtime.GOMAXPROCS(0), height)
	var wg sync.WaitGroup
	for i := range workers {
		rows := img.Pix[i*height/workers*img.Stride : (i+1)*height/workers*img.Stride]
		wg.Go(func() { convertRows(rows) })
	}
	wg.Wait()
}

func to8Bits(v float64) uint8 {
	return uint8(max(0, min(v, 1))*255 + 0.5)
}
