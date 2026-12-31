// Package pipeline applies a style to every photo of a folder, or stacks them into one.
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
	paths, err := find(opts.Input)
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

	errs := make([]error, len(jobs))
	queue := make(chan int)
	var wg sync.WaitGroup
	for range min(max(opts.Workers, 1), len(jobs)) {
		wg.Go(func() {
			for i := range queue {
				if err := process(jobs[i], s, opts.KeepGPS); err != nil {
					errs[i] = fmt.Errorf("%s: %w", jobs[i].source, err)
					continue
				}
				slog.Info("saved", "style", s.Spec().Name, "path", jobs[i].target)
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

// find returns the photos below input, relative to it.
func find(input string) ([]string, error) {
	var paths []string
	err := fs.WalkDir(os.DirFS(input), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !isPhoto(path) {
			return nil
		}
		paths = append(paths, filepath.FromSlash(path))
		return nil
	})
	return paths, err
}

func isPhoto(path string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(path)))
}

func process(j job, s style.Style, keepGPS bool) error {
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
