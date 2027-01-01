// Package compress makes photos smaller, or converts them, with external programs.
package compress

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sincerefly/capybara/internal/tool"
)

var (
	slimdeer = tool.Tool{
		Name:    "slimdeer",
		MacOS:   "brew install heydeer/tap/slimdeer",
		Website: "https://github.com/heydeer/slimdeer",
	}
	oxipng = tool.Tool{
		Name:    "oxipng",
		MacOS:   "brew install oxipng",
		Website: "https://github.com/oxipng/oxipng/releases",
	}
)

type Options struct {
	Lossless bool    // keep every pixel
	Quality  float64 // SSIMULACRA2 score to keep, 0 to 100, unless Lossless
	Size     Size    // only for conversions
	// Render, only for conversions, draws the picture to save, in sRGB, from a
	// JPEG or PNG version of the photo. Size then applies to that picture.
	Render func(path string) (image.Image, error)
}

// Method is a way to compress a photo.
type Method struct {
	Reason string // why this is not the usual method, empty if it is
	tools  []tool.Tool
	run    func(ctx context.Context, source, target string, opts Options) error
}

// Choose returns the method that suits the photo source.
func Choose(source string, opts Options) Method {
	switch {
	case opts.Lossless && isPNG(source):
		return Method{tools: []tool.Tool{oxipng}, run: runOxipng}
	case opts.Lossless:
		return Method{tools: []tool.Tool{tool.Jpegtran}, run: runJpegtran}
	}
	switch layout := readLayout(source); {
	case layout == separateScans:
		return Method{
			Reason: "rearranged first, as slimdeer damages JPEGs with colors in separate scans",
			tools:  []tool.Tool{tool.Jpegtran, slimdeer},
			run:    runRearranged,
		}
	case layout == grayWithProfile && isPNG(source):
		return Method{
			Reason: "without loss, as slimdeer changes the brightness of grayscale PNGs with a color profile",
			tools:  []tool.Tool{oxipng},
			run:    runOxipng,
		}
	}
	return Method{tools: []tool.Tool{slimdeer}, run: runSlimdeer}
}

// Check reports the programs missing to run methods.
func Check(methods []Method) error {
	var errs []error
	checked := map[string]bool{}
	for _, m := range methods {
		for _, t := range m.tools {
			if !checked[t.Name] {
				checked[t.Name] = true
				errs = append(errs, t.Check())
			}
		}
	}
	return errors.Join(errs...)
}

// Run compresses source into target, of the same format. Which metadata target
// has, and whether it is smaller, depends on the method.
func (m Method) Run(ctx context.Context, source, target string, opts Options) error {
	// Absolute paths cannot be mistaken for options.
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	return m.run(ctx, source, target, opts)
}

func runSlimdeer(ctx context.Context, source, target string, opts Options) error {
	quality := strconv.FormatFloat(opts.Quality, 'f', -1, 64)
	err := tool.Run(exec.CommandContext(ctx, slimdeer.Name, source, "-o", target, "--target", quality))
	// slimdeer 0.3.1 fails for JPEGs so plain that any quality is good enough
	// (https://github.com/heydeer/slimdeer/issues/10). They are small anyway.
	if err != nil && strings.Contains(err.Error(), "no such JPEG quality") {
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	}
	return err
}

func runOxipng(ctx context.Context, source, target string, _ Options) error {
	return tool.Run(exec.CommandContext(ctx, oxipng.Name, "-q", "-o", "4", "--out", target, source))
}

func runJpegtran(ctx context.Context, source, target string, _ Options) error {
	return tool.Run(exec.CommandContext(ctx, tool.Jpegtran.Name, "-copy", "none", "-optimize", "-progressive", "-outfile", target, source))
}

// runRearranged gives slimdeer a progressive copy of source with the same pixels.
func runRearranged(ctx context.Context, source, target string, opts Options) error {
	dir, err := os.MkdirTemp("", "capybara-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	progressive := filepath.Join(dir, "progressive.jpg")
	if err := tool.Run(exec.CommandContext(ctx, tool.Jpegtran.Name, "-copy", "all", "-progressive", "-outfile", progressive, source)); err != nil {
		return err
	}
	return runSlimdeer(ctx, progressive, target, opts)
}

func isPNG(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".png")
}
