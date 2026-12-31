package pipeline

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
)

// maxLossyWorkers is low as lossy compression of one photo already uses every
// CPU, and over 2 GB of memory at 24 megapixels.
const maxLossyWorkers = 2

type CompressOptions struct {
	Input    string
	Output   string
	Lossless bool    // keep every pixel
	Quality  float64 // SSIMULACRA2 score to keep, 0 to 100, unless Lossless
	KeepGPS  bool    // keep the location along with the other shooting information
	Workers  int
}

// Compress saves a smaller version of every photo below opts.Input into the
// same relative path below opts.Output. Photos that cannot get smaller keep
// their image data. Like Run, it continues after failures.
func Compress(ctx context.Context, opts CompressOptions) error {
	if err := checkQuality(opts.Quality); err != nil {
		return err
	}
	if err := exif.Check(); err != nil {
		return err
	}
	paths, err := find(opts.Input, extensions...)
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
	how := compress.Options{Lossless: opts.Lossless, Quality: opts.Quality}
	type job struct {
		source, target string
		method         compress.Method
	}
	jobs := make([]job, len(paths))
	methods := make([]compress.Method, len(paths))
	for i, path := range paths {
		source := filepath.Join(opts.Input, path)
		methods[i] = compress.Choose(source, how)
		jobs[i] = job{source, filepath.Join(opts.Output, path), methods[i]}
	}
	if err := compress.Check(methods); err != nil {
		return err
	}

	workers := opts.Workers
	if !opts.Lossless {
		workers = min(workers, maxLossyWorkers)
	}
	var before, after atomic.Int64
	err = forEach(ctx, workers, jobs, func(j job) error {
		from, to, err := compressPhoto(ctx, j.source, j.target, j.method, how, opts.KeepGPS)
		if err != nil {
			return fmt.Errorf("%s: %w", j.source, err)
		}
		before.Add(from)
		after.Add(to)
		attrs := []any{"path", j.target, "size", sizeChange(from, to)}
		if j.method.Reason != "" {
			attrs = append(attrs, "note", j.method.Reason)
		}
		slog.Info("saved", attrs...)
		return nil
	})
	if before.Load() > 0 {
		slog.Info("compressed", "total", sizeChange(before.Load(), after.Load()))
	}
	return err
}

// compressPhoto returns the sizes of source and target.
func compressPhoto(ctx context.Context, source, target string, method compress.Method, how compress.Options, keepGPS bool) (from, to int64, err error) {
	from, to, err = saveTo(source, target, func() error {
		if err := method.Run(ctx, source, target, how); err != nil {
			return err
		}
		return exif.Replace(source, target, keepGPS)
	})
	if err != nil || to < from {
		return from, to, err
	}
	return saveTo(source, target, func() error { return copyPhoto(source, target, keepGPS) })
}

// copyPhoto copies source to target, except for the metadata not kept.
func copyPhoto(source, target string, keepGPS bool) error {
	if err := copyFile(source, target); err != nil {
		return err
	}
	return exif.Replace(source, target, keepGPS)
}

// checkOutside rejects an output folder in the input folder: originals would
// be overwritten, or results processed again.
func checkOutside(output, input string) error {
	if inside, err := isInside(filepath.Join(output, "photo"), input); err != nil {
		return err
	} else if inside {
		return fmt.Errorf("output %q must be outside the input folder %q", output, input)
	}
	return nil
}

func checkQuality(quality float64) error {
	if !(quality >= 0 && quality <= 100) {
		return fmt.Errorf("quality must be from 0 to 100, got %v", quality)
	}
	return nil
}

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// sizeChange formats two sizes, e.g. "1181 KB, was 2570 KB (-54%)".
func sizeChange(from, to int64) string {
	return fmt.Sprintf("%d KB, was %d KB (%+.0f%%)", (to+500)/1000, (from+500)/1000, 100*float64(to-from)/float64(from))
}
