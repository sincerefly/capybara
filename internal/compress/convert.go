package compress

import (
	"context"
	"errors"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kovidgoyal/imaging"
	"github.com/kovidgoyal/imaging/prism/meta/autometa"
	"github.com/kovidgoyal/imaging/prism/meta/icc"

	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/tool"
)

var (
	heifConvert = tool.Tool{
		Name:    "heif-convert",
		MacOS:   "brew install libheif",
		Debian:  "sudo apt install libheif-examples",
		Website: "https://github.com/strukturag/libheif",
	}
	// The WebP decoder for Go shows lossy photos with too little contrast.
	dwebp = tool.Tool{
		Name:    "dwebp",
		MacOS:   "brew install webp",
		Debian:  "sudo apt install webp",
		Website: "https://developers.google.com/speed/webp/download",
	}
)

// ChooseConversion returns the method to convert the photo source to another
// format. The result is upright, and has the color profile of source or is in
// sRGB. PNG keeps every pixel, other formats keep opts.Quality.
func ChooseConversion(source string, to Format) Method {
	m := Method{tools: []tool.Tool{slimdeer}}
	encode := runSlimdeer
	if to == PNG {
		m.tools, encode = []tool.Tool{oxipng}, runOxipng
	}
	decode := func(_ context.Context, source, _ string) (string, error) { return source, nil }
	switch FormatOf(source) {
	case HEIC, AVIF:
		m.tools, decode = append(m.tools, heifConvert), decodeHEIF
	case WebP:
		m.tools, decode = append(m.tools, dwebp), decodeWebP
	}
	m.run = func(ctx context.Context, source, target string, opts Options) error {
		dir, err := os.MkdirTemp("", "capybara-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		if source, err = decode(ctx, source, dir); err != nil {
			return err
		}
		// slimdeer does not turn PNG into JPEG, nor does oxipng read JPEG.
		if to == JPEG || to == PNG && FormatOf(source) != PNG || needsRedraw(source) {
			drawn := filepath.Join(dir, "drawn.png")
			if to == JPEG {
				drawn = filepath.Join(dir, "drawn.jpg")
			}
			if err := draw(source, drawn); err != nil {
				return err
			}
			source = drawn
		}
		return encode(ctx, source, target, opts)
	}
	return m
}

// decodeHEIF saves the first image of a HEIC or AVIF file to dir as an upright
// PNG with its color profile.
func decodeHEIF(ctx context.Context, source, dir string) (string, error) {
	err := tool.Run(exec.CommandContext(ctx, heifConvert.Name, source, filepath.Join(dir, "decoded.png")))
	if err != nil {
		return "", err
	}
	images, err := filepath.Glob(filepath.Join(dir, "decoded*.png")) // decoded-1.png and so on if there are several
	if err != nil {
		return "", err
	}
	if len(images) == 0 {
		return "", errors.New("heif-convert found no image")
	}
	// Some versions leave the orientation of the source, though they turned the pixels.
	return images[0], exif.KeepProfileOnly(images[0])
}

// decodeWebP saves a WebP file to dir as a PNG with its color profile and orientation.
func decodeWebP(ctx context.Context, source, dir string) (string, error) {
	decoded := filepath.Join(dir, "decoded.png")
	if err := tool.Run(exec.CommandContext(ctx, dwebp.Name, "-quiet", source, "-o", decoded)); err != nil {
		return "", err
	}
	return decoded, exif.CopyAppearance(source, decoded)
}

// needsRedraw reports whether slimdeer would get the colors or the orientation
// of a JPEG or PNG wrong.
func needsRedraw(path string) bool {
	if readLayout(path) != ordinary {
		return true
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	metadata, _, err := autometa.Load(file)
	if err != nil || metadata == nil {
		return false
	}
	profile, err := metadata.ICCProfile()
	return err == nil && profile != nil && isMistakenForSRGB(profile)
}

// isMistakenForSRGB reports whether slimdeer 0.3.1 would drop profile because
// of its name, though it is not sRGB (https://github.com/heydeer/slimdeer/issues/14).
func isMistakenForSRGB(profile *icc.Profile) bool {
	name, err := profile.Description()
	return err == nil && strings.Contains(strings.ToLower(name), "srgb") && !profile.IsSRGB()
}

// draw saves the JPEG or PNG source to target, a PNG or a JPEG of the best
// quality, upright and on white if target cannot be transparent. It converts
// colors to sRGB unless slimdeer handles their profile.
func draw(source, target string) error {
	options := []imaging.DecodeOption{imaging.ColorSpace(imaging.NO_CHANGE_OF_COLORSPACE)}
	if FormatOf(target) == JPEG {
		options = append(options, imaging.Background(color.White))
	}
	photo, err := imaging.OpenAll(source, options...)
	if err != nil {
		return err
	}
	profile, err := photo.Metadata.ICCProfile()
	if err != nil {
		return err
	}
	keepProfile := profile != nil && profile.Header.DataColorSpace == icc.ColorSpaceRGB &&
		!isMistakenForSRGB(profile) && !photo.Metadata.CICP.IsSet
	if !keepProfile && (profile != nil || photo.Metadata.CICP.IsSet) {
		if photo, err = imaging.OpenAll(source, options[1:]...); err != nil { // in sRGB
			return err
		}
	}
	if err := imaging.Save(photo.SingleFrame(), target, imaging.JPEGQuality(100)); err != nil {
		return err
	}
	if keepProfile {
		return exif.CopyProfile(source, target)
	}
	return nil
}
