// Package pipeline applies a style to every photo of a folder, stacks them into one, or compresses them.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kovidgoyal/imaging"

	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/style"
)

var (
	extensions        = []string{".jpg", ".jpeg", ".png"}
	convertExtensions = append(extensions[:3:3], ".heic", ".heif", ".webp", ".avif", ".svg", ".svgz")
	// imageExtensions are those worth a warning if skipped.
	imageExtensions = append(convertExtensions[:9:9],
		".gif", ".tif", ".tiff", ".bmp", ".jxl", ".hif", ".psd",
		".dng", ".cr2", ".cr3", ".nef", ".arw", ".raf", ".orf", ".rw2", ".pef")
)

type Options struct {
	Inputs  []string // folders or photos
	Output  string   // folder
	KeepGPS bool     // copy the location along with the other shooting information
	// Overwrite replaces results that exist. Otherwise their photos are skipped.
	Overwrite bool
	Workers   int
}

type job struct {
	photo
	exif exif.Result
}

// Run renders every photo of opts.Inputs into the same relative path below
// opts.Output. A photo that fails does not stop the others; all failures are
// joined into the returned error.
func Run(ctx context.Context, opts Options, s style.Style) error {
	if err := exif.Check(); err != nil {
		return err
	}
	photos, err := collect(opts.Inputs, opts.Output, extensions...)
	if err != nil {
		return err
	}
	if photos = pending(photos, opts.Overwrite); len(photos) == 0 {
		return nil
	}
	jobs := make([]job, len(photos))
	for i, p := range photos {
		jobs[i].photo = p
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

// find returns the files below input that have one of the extensions, relative
// to it. It logs which other images it skips, as they are easily missed.
func find(input string, extensions ...string) ([]string, error) {
	var paths []string
	skipped := map[string]int{} // by extension
	err := fs.WalkDir(os.DirFS(input), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if hasExtension(path, extensions) {
			paths = append(paths, filepath.FromSlash(path))
		} else if hasExtension(path, imageExtensions) && !strings.HasPrefix(entry.Name(), ".") {
			skipped[strings.ToLower(filepath.Ext(path))]++
		}
		return nil
	})
	reportSkipped(input, skipped)
	return paths, err
}

func reportSkipped(input string, skipped map[string]int) {
	if len(skipped) == 0 {
		return
	}
	var kinds, convertible []string
	for _, extension := range slices.Sorted(maps.Keys(skipped)) {
		kinds = append(kinds, fmt.Sprintf("%d %s", skipped[extension], extension))
		if slices.Contains(convertExtensions, extension) {
			convertible = append(convertible, extension)
		}
	}
	attrs := []any{"input", input, "files", strings.Join(kinds, ", ")}
	if len(convertible) > 0 {
		attrs = append(attrs, "hint", "capybara convert can read "+strings.Join(convertible, ", "))
	}
	slog.Warn("skipped images of unsupported formats", attrs...)
}

func hasExtension(path string, extensions []string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(path)))
}

func process(j job, s style.Style, keepGPS bool) error {
	out, err := render(j.source, s, j.exif)
	if err != nil {
		return err
	}
	return save(out, j.source, j.target, exif.CopyOptions{KeepGPS: keepGPS})
}

// render applies s to the photo at path, whose metadata is info.
func render(path string, s style.Style, info exif.Result) (image.Image, error) {
	if info.Err != nil {
		return nil, fmt.Errorf("read exif: %w", info.Err)
	}
	img, err := open(path)
	if err != nil {
		return nil, fmt.Errorf("open image: %w", err)
	}
	out, err := s.Render(style.Photo{Image: img, Exif: info.Info})
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	return out, nil
}

// save writes img to target, with the shooting information of the photo source.
func save(img image.Image, source, target string, opts exif.CopyOptions) error {
	var copyErr error
	_, _, _, err := saveTo(source, target, func(target string) (string, error) {
		if err := imaging.Save(img, target); err != nil {
			return "", fmt.Errorf("save image: %w", err)
		}
		opts.Size = img.Bounds().Size()
		copyErr = exif.Copy(source, target, opts)
		return target, nil
	})
	if err == nil && copyErr != nil {
		return fmt.Errorf("saved %s without shooting information: %w", target, copyErr)
	}
	return err
}
