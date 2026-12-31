package rotate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
)

const signature = "\x89PNG\r\n\x1a\n"

// PNG saves source to target, turned by o and without metadata, except for
// marks of its color space other than an ICC profile.
func PNG(source, target string, o Orientation) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	colors, err := colorChunks(data)
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	turned, err := turn(img, o)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, turned); err != nil {
		return err
	}
	const headerEnd = len(signature) + 25 // IHDR comes first and has a fixed size
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	for _, part := range [][]byte{out.Bytes()[:headerEnd], colors, out.Bytes()[headerEnd:]} {
		if _, err := file.Write(part); err != nil {
			_ = file.Close()
			return err
		}
	}
	return file.Close()
}

// colorChunks returns the chunks of a PNG that say what its colors mean, which
// image/png ignores. It fails for files that image/png would not keep whole.
func colorChunks(data []byte) ([]byte, error) {
	var colors []byte
	var grayAlpha bool
	if !bytes.HasPrefix(data, []byte(signature)) {
		return nil, errors.New("not a PNG")
	}
	for rest := data[len(signature):]; len(rest) >= 12; {
		size := uint64(binary.BigEndian.Uint32(rest)) + 12 // length, type and checksum
		if size > uint64(len(rest)) {
			break
		}
		chunk := rest[:size]
		rest = rest[size:]
		switch string(chunk[4:8]) {
		case "IHDR":
			grayAlpha = size == 25 && chunk[17] == 4
		case "acTL":
			return nil, errors.New("animated PNG is not supported")
		case "iCCP":
			if grayAlpha { // would be saved as RGB, which cannot have that profile
				return nil, errors.New("grayscale PNG with transparency and a color profile is not supported")
			}
		case "cICP", "gAMA", "cHRM", "sRGB":
			colors = append(colors, chunk...)
		case "IDAT":
			return colors, nil
		}
	}
	return colors, nil
}

// turn returns img, as decoded by image/png, turned by o. It keeps the type,
// and so every bit of every pixel.
func turn(img image.Image, o Orientation) (image.Image, error) {
	size := img.Bounds().Size()
	rect := image.Rectangle{Max: size}
	if o.SwapsSides() {
		rect.Max = image.Pt(size.Y, size.X)
	}
	switch img := img.(type) {
	case *image.Gray:
		out := image.NewGray(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 1, o)
		return out, nil
	case *image.Gray16:
		out := image.NewGray16(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 2, o)
		return out, nil
	case *image.Paletted:
		out := image.NewPaletted(rect, img.Palette)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 1, o)
		return out, nil
	case *image.RGBA:
		out := image.NewRGBA(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 4, o)
		return out, nil
	case *image.NRGBA:
		out := image.NewNRGBA(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 4, o)
		return out, nil
	case *image.RGBA64:
		out := image.NewRGBA64(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 8, o)
		return out, nil
	case *image.NRGBA64:
		out := image.NewNRGBA64(rect)
		move(out.Pix, out.Stride, img.Pix, img.Stride, size, 8, o)
		return out, nil
	}
	return nil, fmt.Errorf("unexpected image type %T", img)
}

// move copies the pixels of from, which take depth bytes each and are size.X
// wide and size.Y high, to their turned place in to.
func move(to []uint8, toStride int, from []uint8, fromStride int, size image.Point, depth int, o Orientation) {
	right, down := depth, toStride // steps in to for a step to the right and down in from
	start := 0
	lastX, lastY := size.X-1, size.Y-1
	switch o {
	case Upright:
	case FlipHorizontal:
		start, right = lastX*depth, -depth
	case Rotate180:
		start, right, down = lastY*toStride+lastX*depth, -depth, -toStride
	case FlipVertical:
		start, down = lastY*toStride, -toStride
	case Transpose:
		right, down = toStride, depth
	case Rotate90:
		start, right, down = lastY*depth, toStride, -depth
	case Transverse:
		start, right, down = lastX*toStride+lastY*depth, -toStride, -depth
	case Rotate270:
		start, right, down = lastX*toStride, -toStride, depth
	}
	for y := range size.Y {
		row := from[y*fromStride:]
		at := start + y*down
		for x := range size.X {
			copy(to[at:at+depth], row[x*depth:])
			at += right
		}
	}
}
