package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
)

type ConvertOptions struct {
	Inputs  []string // folders or photos
	Output  string   // folder
	To      string   // format, see compress.ParseFormat; not for Resize
	Size    compress.Size
	Quality float64 // SSIMULACRA2 score to keep, 0 to 100, except for PNG
	KeepGPS bool    // keep the location along with the other shooting information
	Workers int
}

// Convert saves every photo of opts.Inputs in another format to opts.Output,
// and in another size if opts.Size says so. Photos that already have the format
// and size keep their image data. Like Run, it continues after failures.
func Convert(ctx context.Context, opts ConvertOptions) error {
	to, err := compress.ParseFormat(opts.To)
	if err != nil {
		return err
	}
	return convert(ctx, opts, to, ".jpg", ".jpeg", ".png", ".heic", ".heif", ".webp", ".avif", ".svg", ".svgz")
}

// Resize is like Convert, but photos keep their format.
func Resize(ctx context.Context, opts ConvertOptions) error {
	if opts.Size.IsZero() {
		return errors.New("give a scale, width or height")
	}
	return convert(ctx, opts, "", ".jpg", ".jpeg", ".png", ".webp", ".avif")
}

// convert saves photos as to, or if that is empty, in their own format.
func convert(ctx context.Context, opts ConvertOptions, to compress.Format, extensions ...string) error {
	if err := checkQuality(opts.Quality); err != nil {
		return err
	}
	if err := opts.Size.Check(); err != nil {
		return err
	}
	if err := exif.Check(); err != nil {
		return err
	}
	photos, err := collect(opts.Inputs, opts.Output, extensions...)
	if err != nil || len(photos) == 0 {
		return err
	}

	type job struct {
		photo
		from   compress.Format
		method *compress.Method // nil to copy
	}
	jobs := make([]job, len(photos))
	var methods []compress.Method
	workers := opts.Workers
	for i := range photos {
		p := &photos[i]
		from, to := compress.FormatOf(p.source), to
		if to == "" {
			if to = from; to == compress.HEIC {
				return fmt.Errorf("%s is a HEIC photo, which can only be saved in another format; use convert", p.source)
			}
		}
		if compress.FormatOfName(p.target) != to {
			p.target = strings.TrimSuffix(p.target, filepath.Ext(p.target)) + to.Extension()
		}
		jobs[i] = job{photo: *p, from: from}
		if from != to || !opts.Size.IsZero() {
			method := compress.ChooseConversion(p.source, to)
			jobs[i].method = &method
			methods = append(methods, method)
		}
		if to != compress.PNG {
			workers = min(workers, maxLossyWorkers)
		}
	}
	if err := checkTargets(photos); err != nil {
		return err
	}
	if err := compress.Check(methods); err != nil {
		return err
	}

	var before, after atomic.Int64
	err = forEach(ctx, workers, jobs, func(j job) error {
		copied := j.method == nil
		from, to, err := saveTo(j.source, j.target, func() error {
			if !copied {
				err := j.method.Run(ctx, j.source, j.target, compress.Options{Quality: opts.Quality, Size: opts.Size})
				if copied = errors.Is(err, compress.ErrUnchanged); err != nil && !copied {
					return err
				}
			}
			switch {
			case copied:
				return copyPhoto(j.source, j.target, opts.KeepGPS)
			case j.from == compress.SVG: // a drawing
				return nil
			}
			return exif.CopyUpright(j.source, j.target, opts.KeepGPS)
		})
		if err != nil {
			return fmt.Errorf("%s: %w", j.source, err)
		}
		before.Add(from)
		after.Add(to)
		attrs := []any{"path", j.target, "size", sizeChange(from, to)}
		if copied {
			attrs = append(attrs, "note", "copied, as it needs no change")
		}
		slog.Info("saved", attrs...)
		return nil
	})
	if before.Load() > 0 {
		slog.Info("converted", "total", sizeChange(before.Load(), after.Load()))
	}
	return err
}

// saveTo runs save, which creates target, and returns the sizes of source and
// target. It leaves no target if save fails, as that may still hold the location.
func saveTo(source, target string, save func() error) (from, to int64, err error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(target)
		}
	}()
	if err := save(); err != nil {
		return 0, 0, err
	}
	before, err := os.Stat(source)
	if err != nil {
		return 0, 0, err
	}
	after, err := os.Stat(target)
	if err != nil {
		return 0, 0, err
	}
	return before.Size(), after.Size(), nil
}
