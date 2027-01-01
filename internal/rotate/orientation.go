// Package rotate turns and flips JPEG and PNG photos without loss.
package rotate

import (
	"fmt"
	"os"

	"github.com/kovidgoyal/imaging/exif"
	"github.com/kovidgoyal/imaging/prism/meta/autometa"
)

// Orientation says how to turn the stored pixels to see the photo upright. The
// values are those of exif.
type Orientation int

const (
	Upright        Orientation = 1
	FlipHorizontal Orientation = 2
	Rotate180      Orientation = 3
	FlipVertical   Orientation = 4
	Transpose      Orientation = 5
	Rotate90       Orientation = 6 // clockwise, as all angles
	Transverse     Orientation = 7
	Rotate270      Orientation = 8
)

// ParseAngle checks an angle in degrees, clockwise or, if negative,
// counterclockwise, and returns it from 0 to 270.
func ParseAngle(angle int) (int, error) {
	if angle%90 != 0 {
		return 0, fmt.Errorf("angle must be a multiple of 90, got %d", angle)
	}
	return (angle%360 + 360) % 360, nil
}

// Turned returns the orientation that also turns the upright photo by angle,
// which is from 0 to 270.
func (o Orientation) Turned(angle int) Orientation {
	quarter := map[Orientation]Orientation{
		Upright: Rotate90, Rotate90: Rotate180, Rotate180: Rotate270, Rotate270: Upright,
		FlipHorizontal: Transverse, Transverse: FlipVertical, FlipVertical: Transpose, Transpose: FlipHorizontal,
	}
	for ; angle > 0; angle -= 90 {
		o = quarter[o]
	}
	return o
}

// Mirrored returns the orientation that also flips the upright photo from left
// to right.
func (o Orientation) Mirrored() Orientation {
	return map[Orientation]Orientation{
		Upright: FlipHorizontal, FlipHorizontal: Upright, Rotate180: FlipVertical, FlipVertical: Rotate180,
		Transpose: Rotate90, Rotate90: Transpose, Transverse: Rotate270, Rotate270: Transverse,
	}[o]
}

// SwapsSides reports whether width becomes height.
func (o Orientation) SwapsSides() bool { return o >= Transpose }

// Read returns the orientation a photo is marked with. Like viewers, it takes
// photos without a valid mark as upright.
func Read(path string) (Orientation, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = file.Close() }()
	metadata, _, err := autometa.Load(file)
	if err != nil {
		return 0, err
	}
	if metadata == nil {
		return Upright, nil
	}
	tags, err := metadata.Exif()
	if err != nil || tags == nil {
		return Upright, nil
	}
	tag, err := tags.Get(exif.Orientation)
	if err != nil {
		return Upright, nil
	}
	value, err := tag.Int(0)
	if err != nil || value < 1 || value > 8 {
		return Upright, nil
	}
	return Orientation(value), nil
}
