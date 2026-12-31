// Package pipeline applies a style to every photo of a folder, stacks them into one, or compresses them.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kovidgoyal/imaging"

	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/style"
)

var extensions = []string{".jpg", ".jpeg", ".png"}

type Options struct {
	Input   string
	Output  string
	KeepGPS bool // copy the location along with the other shooting information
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
	jobs := make([]job, len(paths))
	for i, path := range paths {
		jobs[i] = job{source: filepath.Join(opts.Input, path), target: filepath.Join(opts.Output, path)}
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

	return forEach(ctx, opts.Workers, jobs, func(j job) error {
		if err := process(j, s, opts.KeepGPS); err != nil {
			return fmt.Errorf("%s: %w", j.source, err)
		}
		slog.Info("saved", "style", s.Spec().Name, "path", j.target)
		return nil
	})
}

// forEach calls do for every item, on up to workers goroutines, until ctx is
// done. It returns all errors joined, in the order of items.
func forEach[T any](ctx context.Context, workers int, items []T, do func(T) error) error {
	errs := make([]error, len(items))
	queue := make(chan int)
	var wg sync.WaitGroup
	for range min(max(workers, 1), len(items)) {
		wg.Go(func() {
			for i := range queue {
				errs[i] = do(items[i])
			}
		})
	}
dispatch:
	for i := range items {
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

// find returns the files below input that have one of the extensions, relative to it.
func find(input string, extensions ...string) ([]string, error) {
	var paths []string
	err := fs.WalkDir(os.DirFS(input), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !hasExtension(path, extensions) {
			return nil
		}
		paths = append(paths, filepath.FromSlash(path))
		return nil
	})
	return paths, err
}

func hasExtension(path string, extensions []string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(path)))
}

func process(j job, s style.Style, keepGPS bool) error {
	if j.exif.Err != nil {
		return fmt.Errorf("read exif: %w", j.exif.Err)
	}
	img, err := open(j.source)
	if err != nil {
		return fmt.Errorf("open image: %w", err)
	}
	out, err := s.Render(style.Photo{Image: img, Exif: j.exif.Info})
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}
	return save(out, j.source, j.target, exif.CopyOptions{KeepGPS: keepGPS})
}

// save writes img to target, with the shooting information of the photo source.
func save(img image.Image, source, target string, opts exif.CopyOptions) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := imaging.Save(img, target); err != nil {
		return fmt.Errorf("save image: %w", err)
	}
	opts.Size = img.Bounds().Size()
	if err := exif.Copy(source, target, opts); err != nil {
		return fmt.Errorf("saved %s without shooting information: %w", target, err)
	}
	return nil
}
