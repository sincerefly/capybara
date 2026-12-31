package pipeline

import (
	"context"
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
	Input   string
	Output  string
	To      string  // format, see compress.ParseFormat
	Quality float64 // SSIMULACRA2 score to keep, 0 to 100, unless To is PNG
	KeepGPS bool    // keep the location along with the other shooting information
	Workers int
}

// Convert saves every photo below opts.Input in another format, into the same
// relative path below opts.Output but for the extension. Photos that already
// have the format keep their image data. Like Run, it continues after failures.
func Convert(ctx context.Context, opts ConvertOptions) error {
	to, err := compress.ParseFormat(opts.To)
	if err != nil {
		return err
	}
	if err := checkQuality(opts.Quality); err != nil {
		return err
	}
	if err := exif.Check(); err != nil {
		return err
	}
	paths, err := find(opts.Input, ".jpg", ".jpeg", ".png", ".heic", ".heif", ".webp", ".avif")
	if err != nil {
		return fmt.Errorf("load input folder: %w", err)
	}
	if len(paths) == 0 {
		slog.Warn("no photos found", "input", opts.Input)
		return nil
	}
	if err := checkOutside(opts.Output, opts.Input); err != nil {
		return err
	}

	type job struct {
		source, target string
		method         *compress.Method // nil to copy
	}
	jobs := make([]job, len(paths))
	var methods []compress.Method
	sources := map[string]string{} // by target
	for i, path := range paths {
		source := filepath.Join(opts.Input, path)
		target := filepath.Join(opts.Output, strings.TrimSuffix(path, filepath.Ext(path))+to.Extension())
		key := strings.ToLower(target) // many file systems ignore case
		if other, taken := sources[key]; taken {
			return fmt.Errorf("%s and %s would both be saved as %s, rename one of them", other, source, target)
		}
		sources[key] = source
		jobs[i] = job{source: source, target: target}
		if compress.FormatOf(source) != to {
			method := compress.ChooseConversion(source, to)
			jobs[i].method = &method
			methods = append(methods, method)
		}
	}
	if err := compress.Check(methods); err != nil {
		return err
	}

	workers := opts.Workers
	if to != compress.PNG {
		workers = min(workers, maxLossyWorkers)
	}
	var before, after atomic.Int64
	err = forEach(ctx, workers, jobs, func(j job) error {
		convert := func() error {
			return copyPhoto(j.source, j.target, opts.KeepGPS)
		}
		if j.method != nil {
			convert = func() error {
				if err := j.method.Run(ctx, j.source, j.target, compress.Options{Quality: opts.Quality}); err != nil {
					return err
				}
				return exif.CopyUpright(j.source, j.target, opts.KeepGPS)
			}
		}
		from, to, err := saveTo(j.source, j.target, convert)
		if err != nil {
			return fmt.Errorf("%s: %w", j.source, err)
		}
		before.Add(from)
		after.Add(to)
		attrs := []any{"path", j.target, "size", sizeChange(from, to)}
		if j.method == nil {
			attrs = append(attrs, "note", "copied, as it already has the format")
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
