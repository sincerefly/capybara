// Package pipeline applies a style to every photo of a folder.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/disintegration/imaging"

	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/style"
)

var extensions = []string{".jpg", ".jpeg", ".png"}

type Options struct {
	Input   string
	Output  string
	Workers int
}

type job struct {
	source, target string
	exif           exif.Result
}

// Run renders every photo below opts.Input into the same relative path below
// opts.Output. A photo that fails does not stop the others; all failures are
// joined into the returned error.
func Run(ctx context.Context, opts Options, s style.Style) error {
	jobs, err := collect(opts.Input, opts.Output)
	if err != nil {
		return fmt.Errorf("load input folder: %w", err)
	}
	if len(jobs) == 0 {
		slog.Warn("no photos found", "input", opts.Input)
		return nil
	}

	if s.Spec().NeedsExif {
		sources := make([]string, len(jobs))
		for i, j := range jobs {
			sources[i] = j.source
		}
		results, err := exif.Read(sources)
		if err != nil {
			return err
		}
		for i, result := range results {
			jobs[i].exif = result
		}
	}

	errs := make([]error, len(jobs))
	queue := make(chan int)
	var wg sync.WaitGroup
	for range min(max(opts.Workers, 1), len(jobs)) {
		wg.Go(func() {
			for i := range queue {
				if err := process(jobs[i], s); err != nil {
					errs[i] = fmt.Errorf("%s: %w", jobs[i].source, err)
				}
			}
		})
	}
dispatch:
	for i := range jobs {
		select {
		case queue <- i:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(queue)
	wg.Wait()
	return errors.Join(append(errs, ctx.Err())...)
}

func collect(input, output string) ([]job, error) {
	var jobs []job
	err := fs.WalkDir(os.DirFS(input), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !slices.Contains(extensions, strings.ToLower(filepath.Ext(path))) {
			return nil
		}
		path = filepath.FromSlash(path)
		jobs = append(jobs, job{source: filepath.Join(input, path), target: filepath.Join(output, path)})
		return nil
	})
	return jobs, err
}

func process(j job, s style.Style) error {
	if j.exif.Err != nil {
		return fmt.Errorf("read exif: %w", j.exif.Err)
	}
	img, err := imaging.Open(j.source, imaging.AutoOrientation(true))
	if err != nil {
		return fmt.Errorf("open image: %w", err)
	}
	out, err := s.Render(style.Photo{Image: img, Exif: j.exif.Info})
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(j.target), 0o755); err != nil {
		return err
	}
	if err := imaging.Save(out, j.target); err != nil {
		return fmt.Errorf("save image: %w", err)
	}
	slog.Info("saved", "style", s.Spec().Name, "path", j.target)
	return nil
}
