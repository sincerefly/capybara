package compress

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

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
	rsvgConvert = tool.Tool{
		Name:    "rsvg-convert",
		MacOS:   "brew install librsvg",
		Debian:  "sudo apt install librsvg2-bin",
		Website: "https://gitlab.gnome.org/GNOME/librsvg",
	}
)

// ErrUnchanged means that a photo already has the format and size asked for.
var ErrUnchanged = errors.New("photo already has the format and size")

// ChooseConversion returns the method to convert the photo source to another
// format or, with opts.Size, to another size. The result is upright, and has the
// color profile of source or is in sRGB. PNG keeps every pixel unless resized,
// other formats keep opts.Quality.
func ChooseConversion(source string, to Format) Method {
	from := FormatOf(source)
	m := Method{tools: decoders(from)}
	encode := runSlimdeer
	switch to {
	case PNG:
		m.tools, encode = append(m.tools, oxipng), runOxipng
	case JPEG:
		m.tools = append(m.tools, tool.Cjpeg, slimdeer)
	default:
		m.tools = append(m.tools, slimdeer)
	}
	m.run = func(ctx context.Context, source, target string, opts Options) error {
		dir, err := os.MkdirTemp("", "capybara-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		source, size, err := load(ctx, source, dir, opts)
		if err != nil {
			return err
		}
		prepared, resized, err := prepare(ctx, source, dir, to, size)
		if err != nil {
			return err
		}
		if from == to && !resized && opts.Render == nil {
			return ErrUnchanged
		}
		return encode(ctx, prepared, target, opts)
	}
	return m
}

// Auto saves a photo as whichever of JPEG and PNG is smaller at opts.Quality:
// that depends on the picture, and both open everywhere.
type Auto struct {
	source  string
	from    Format
	formats []Format // to try
}

// ChooseAuto returns how to save source.
func ChooseAuto(source string) Auto {
	a := Auto{source, FormatOf(source), []Format{JPEG, PNG}}
	if a.from == JPEG || a.from == HEIC {
		a.formats = a.formats[:1] // from a camera: PNG would take long, and be several times larger
	}
	return a
}

// Method returns the tools for Check.
func (a Auto) Method() Method {
	return Method{tools: append(decoders(a.from), tool.Cjpeg, slimdeer)}
}

// Run saves the photo to target with the extension of the format chosen, and
// returns that path. The result is like that of ChooseConversion.
//
// It returns ErrUnchanged if the photo is a JPEG or PNG that would hardly get
// smaller, as that is not worth the loss.
func (a Auto) Run(ctx context.Context, target string, opts Options) (string, error) {
	source, err := filepath.Abs(a.source)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "capybara-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	source, size, err := load(ctx, source, dir, opts)
	if err != nil {
		return "", err
	}
	formats := a.formats
	if len(formats) > 1 || opts.Render != nil { // borders can be transparent
		if transparent, err := isTransparent(source); err != nil {
			return "", err
		} else if transparent {
			formats = []Format{PNG}
		}
	}

	var best []byte
	var chosen Format
	changed := a.from != JPEG && a.from != PNG || opts.Render != nil
	for _, to := range formats {
		prepared, resized, err := prepare(ctx, source, dir, to, size)
		if err != nil {
			return "", err
		}
		changed = changed || resized
		result := filepath.Join(dir, "result"+to.Extension())
		if err := runSlimdeer(ctx, prepared, result, opts); err != nil {
			return "", err
		}
		data, err := os.ReadFile(result)
		if err != nil {
			return "", err
		}
		if best == nil || len(data) < len(best) {
			best, chosen = data, to
		}
	}
	if !changed && int64(len(best)) > info.Size()*95/100 {
		return "", ErrUnchanged
	}
	target = strings.TrimSuffix(target, filepath.Ext(target)) + chosen.Extension()
	return target, os.WriteFile(target, best, 0o644)
}

func isTransparent(path string) (bool, error) {
	img, err := imaging.Open(path, imaging.ColorSpace(imaging.NO_CHANGE_OF_COLORSPACE))
	if err != nil {
		return false, err
	}
	return !imaging.IsOpaque(img), nil
}

// decoders returns the tools decode needs.
func decoders(from Format) []tool.Tool {
	switch from {
	case HEIC, AVIF:
		return []tool.Tool{heifConvert}
	case WebP:
		return []tool.Tool{dwebp}
	case SVG:
		return []tool.Tool{rsvgConvert}
	}
	return nil
}

// load returns the JPEG or PNG to save: source, or a file in dir. It also
// returns the size still to be given to it.
func load(ctx context.Context, source, dir string, opts Options) (string, Size, error) {
	decoded, size, err := decode(ctx, source, dir, opts.Size)
	if err != nil || opts.Render == nil {
		return decoded, size, err
	}
	if size != opts.Size { // an SVG, to which Render may add a border
		size = Size{Width: opts.Size.Width, Height: opts.Size.Height}
	}
	img, err := opts.Render(decoded)
	if err != nil {
		return "", Size{}, err
	}
	old := img.Bounds().Size()
	if width, height := size.Of(old.X, old.Y); width != old.X || height != old.Y {
		img = imaging.Resize(img, width, height, imaging.Lanczos)
	}
	rendered := filepath.Join(dir, "styled.png")
	return rendered, Size{}, imaging.Save(img, rendered, imaging.PNGCompressionLevel(png.BestSpeed))
}

// Decode returns source if it is a JPEG or PNG, or else saves it to dir as a PNG.
func Decode(ctx context.Context, source, dir string) (string, error) {
	// Absolute paths cannot be mistaken for options.
	source, err := filepath.Abs(source)
	if err != nil {
		return "", err
	}
	decoded, _, err := decode(ctx, source, dir, Size{})
	return decoded, err
}

// decode returns source if it is a JPEG or PNG, or else saves it to dir as a
// PNG. It also returns the size still to be given to the photo.
func decode(ctx context.Context, source, dir string, size Size) (string, Size, error) {
	var err error
	switch FormatOf(source) {
	case HEIC, AVIF:
		source, err = decodeHEIF(ctx, source, dir)
	case WebP:
		source, err = decodeWebP(ctx, source, dir)
	case SVG:
		source, err = render(ctx, source, dir, size)
		size = Size{} // done, and sharper than resizing pixels
	}
	return source, size, err
}

// prepare returns a file that slimdeer, or oxipng for PNG, turns into a correct
// result: the JPEG or PNG source, or a new file in dir.
func prepare(ctx context.Context, source, dir string, to Format, size Size) (path string, resized bool, err error) {
	// slimdeer does not turn PNG into JPEG or back, nor does oxipng read JPEG.
	if size.IsZero() && to != JPEG && (to != PNG || FormatOf(source) == PNG) && !needsRedraw(source) {
		return source, false, nil
	}
	drawn := filepath.Join(dir, "drawn-for-"+string(to)+".png")
	if to == JPEG {
		drawn = filepath.Join(dir, "drawn.jpg")
	}
	resized, err = draw(ctx, source, drawn, size)
	return drawn, resized, err
}

// render saves an SVG file to dir as a PNG of the given size, or else of its own.
func render(ctx context.Context, source, dir string, size Size) (string, error) {
	rendered := filepath.Join(dir, "rendered.png")
	args := []string{"--keep-aspect-ratio", "--output", rendered}
	if size.Scale > 0 {
		args = append(args, "--zoom", strconv.FormatFloat(size.Scale, 'f', -1, 64))
	}
	if size.Width > 0 {
		args = append(args, "--width", strconv.Itoa(size.Width))
	}
	if size.Height > 0 {
		args = append(args, "--height", strconv.Itoa(size.Height))
	}
	return rendered, tool.Run(exec.CommandContext(ctx, rsvgConvert.Name, append(args, source)...))
}

// heifHasLevels reports whether heif-convert can compress less, as it can since 1.16.
var heifHasLevels = sync.OnceValue(func() bool {
	help, _ := exec.Command(heifConvert.Name, "--help").CombinedOutput() // some versions exit with an error
	return bytes.Contains(help, []byte("--png-compression-level"))
})

// decodeHEIF saves the first image of a HEIC or AVIF file to dir as an upright
// PNG with its color profile.
func decodeHEIF(ctx context.Context, source, dir string) (string, error) {
	args := []string{source, filepath.Join(dir, "decoded.png")}
	if heifHasLevels() {
		// The file is temporary, and compressing it well takes longer than all the rest.
		args = append([]string{"--png-compression-level", "1"}, args...)
	}
	if err := tool.Run(exec.CommandContext(ctx, heifConvert.Name, args...)); err != nil {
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
// colors to sRGB unless slimdeer handles their profile, and reports whether size
// made a difference.
func draw(ctx context.Context, source, target string, size Size) (resized bool, err error) {
	options := []imaging.DecodeOption{imaging.ColorSpace(imaging.NO_CHANGE_OF_COLORSPACE)}
	if FormatOf(target) == JPEG {
		options = append(options, imaging.Background(color.White))
	}
	if !size.IsZero() {
		options = append(options, imaging.ResizeCallback(func(width, height int) (int, int) {
			newWidth, newHeight := size.Of(width, height)
			resized = newWidth != width || newHeight != height
			return newWidth, newHeight
		}))
	}
	photo, err := imaging.OpenAll(source, options...)
	if err != nil {
		return false, err
	}
	profile, err := photo.Metadata.ICCProfile()
	if err != nil {
		return false, err
	}
	keepProfile := profile != nil && profile.Header.DataColorSpace == icc.ColorSpaceRGB &&
		!isMistakenForSRGB(profile) && !photo.Metadata.CICP.IsSet
	if !keepProfile && (profile != nil || photo.Metadata.CICP.IsSet) {
		if photo, err = imaging.OpenAll(source, options[1:]...); err != nil { // in sRGB
			return false, err
		}
	}
	if FormatOf(target) == JPEG {
		err = saveJPEG(ctx, photo.SingleFrame(), target)
	} else {
		err = imaging.Save(photo.SingleFrame(), target)
	}
	if err != nil {
		return false, err
	}
	if keepProfile {
		return resized, exif.CopyProfile(source, target)
	}
	return resized, nil
}

// saveJPEG saves the opaque img in the best quality. Unlike image/jpeg, it keeps
// the full resolution of colors: slimdeer compares its result with this file, so
// it would not notice what is lost here.
func saveJPEG(ctx context.Context, img image.Image, target string) error {
	size := img.Bounds().Size()
	pixels := imaging.Clone(img)
	ppm := fmt.Appendf(make([]byte, 0, 32+3*size.X*size.Y), "P6 %d %d 255\n", size.X, size.Y)
	for i := 0; i < len(pixels.Pix); i += 4 {
		ppm = append(ppm, pixels.Pix[i:i+3]...)
	}
	cmd := exec.CommandContext(ctx, tool.Cjpeg.Name, "-quality", "100", "-sample", "1x1", "-outfile", target)
	cmd.Stdin = bytes.NewReader(ppm)
	return tool.Run(cmd)
}
