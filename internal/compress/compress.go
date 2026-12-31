// Package compress makes JPEG and PNG files smaller with external programs.
package compress

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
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
	jpegtran = tool.Tool{
		Name:    "jpegtran",
		MacOS:   "brew install jpeg-turbo",
		Debian:  "sudo apt install libjpeg-turbo-progs",
		Website: "https://libjpeg-turbo.org/",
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
}

// Check reports the programs missing to compress paths.
func Check(paths []string, opts Options) error {
	if !opts.Lossless {
		return slimdeer.Check()
	}
	var errs []error
	if slices.ContainsFunc(paths, isPNG) {
		errs = append(errs, oxipng.Check())
	}
	if slices.ContainsFunc(paths, func(path string) bool { return !isPNG(path) }) {
		errs = append(errs, jpegtran.Check())
	}
	return errors.Join(errs...)
}

// File compresses source into target, of the same format. Which metadata
// target has, and whether it is smaller, depends on the program.
func File(ctx context.Context, source, target string, opts Options) error {
	// Absolute paths cannot be mistaken for options.
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	switch {
	case !opts.Lossless:
		if err := checkLossy(source); err != nil {
			return fmt.Errorf("%w; use --lossless for this photo", err)
		}
		quality := strconv.FormatFloat(opts.Quality, 'f', -1, 64)
		return tool.Run(exec.CommandContext(ctx, slimdeer.Name, source, "-o", target, "--target", quality))
	case isPNG(source):
		return tool.Run(exec.CommandContext(ctx, oxipng.Name, "-q", "-o", "4", "--out", target, source))
	default:
		return tool.Run(exec.CommandContext(ctx, jpegtran.Name, "-copy", "none", "-optimize", "-progressive", "-outfile", target, source))
	}
}

func isPNG(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".png")
}
