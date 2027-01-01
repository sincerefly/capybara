package pipeline

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kovidgoyal/imaging"

	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/startrail"
)

// Orders in which StarTrail stacks photos.
const (
	SortName = "name" // file name, with numbers compared by value
	SortTime = "time" // exif CreateDate, then file name
)

type StarTrailOptions struct {
	Input     string // folder
	Output    string // file
	Decay     float64
	Sort      string
	KeepGPS   bool // copy the location along with the other shooting information
	Overwrite bool // replace Output if it exists
	Workers   int
}

// StarTrail stacks every photo below opts.Input into the single photo
// opts.Output. Unlike Run it stops at the first failure, as a missing photo
// would leave a gap in the trails. The result gets the shooting information of
// the first photo.
func StarTrail(ctx context.Context, opts StarTrailOptions) error {
	stack, err := startrail.New(opts.Decay)
	if err != nil {
		return err
	}
	if opts.Sort != SortName && opts.Sort != SortTime {
		return fmt.Errorf("sort must be %q or %q, got %q", SortName, SortTime, opts.Sort)
	}
	if !hasExtension(opts.Output, extensions) {
		return fmt.Errorf("output %q must be a file ending in %s", opts.Output, strings.Join(extensions, ", "))
	}
	if !opts.Overwrite && exists(opts.Output) {
		return fmt.Errorf("output %q exists, use --overwrite to replace it", opts.Output)
	}
	if err := exif.Check(); err != nil {
		return err
	}
	paths, err := find(opts.Input, extensions...)
	if err != nil {
		return fmt.Errorf("load input folder: %w", err)
	}
	if len(paths) == 0 {
		return fmt.Errorf("no photos found in %q", opts.Input)
	}
	// The next run would stack the result, or this one overwrite a source.
	if inside, err := isInside(opts.Output, opts.Input); err != nil {
		return err
	} else if inside {
		return fmt.Errorf("output %q must be outside the input folder %q", opts.Output, opts.Input)
	}

	slices.SortFunc(paths, naturalCompare)
	for i, path := range paths {
		paths[i] = filepath.Join(opts.Input, path)
	}
	if opts.Sort == SortTime {
		results, err := exif.Read(paths)
		if err != nil {
			return err
		}
		if paths, err = sortByTaken(paths, results); err != nil {
			return err
		}
	}
	slog.Info("stacking", "photos", len(paths), "first", paths[0], "last", paths[len(paths)-1])

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := 0
	for result := range decode(ctx, paths, opts.Workers) {
		d := <-result
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.err == nil {
			d.err = stack.Add(d.img)
		}
		if d.err != nil {
			return fmt.Errorf("%s: %w", paths[done], d.err)
		}
		done++
		slog.Info("stacked", "path", paths[done-1], "progress", fmt.Sprintf("%d/%d", done, len(paths)))
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	img, err := stack.Image()
	if err != nil {
		return err
	}
	if err := save(img, paths[0], opts.Output, exif.CopyOptions{KeepGPS: opts.KeepGPS, Stacked: true}); err != nil {
		return err
	}
	slog.Info("saved", "path", opts.Output)
	return nil
}

type decoded struct {
	img *image.NRGBA
	err error
}

// decode loads photos concurrently and delivers them in order. At most workers
// photos are loading or waiting, whatever the number of paths.
func decode(ctx context.Context, paths []string, workers int) <-chan chan decoded {
	queue := make(chan chan decoded, max(workers, 1)-1)
	go func() {
		defer close(queue)
		for _, path := range paths {
			result := make(chan decoded, 1)
			select {
			case queue <- result:
			case <-ctx.Done():
				return
			}
			go func() {
				img, err := open(path)
				if err != nil {
					result <- decoded{err: fmt.Errorf("open image: %w", err)}
					return
				}
				result <- decoded{img: imaging.Clone(img)}
			}()
		}
	}()
	return queue
}

// sortByTaken orders paths by shooting time, keeping the order of those taken
// in the same second.
func sortByTaken(paths []string, results []exif.Result) ([]string, error) {
	type shot struct {
		path  string
		taken time.Time
	}
	shots := make([]shot, len(paths))
	var errs []error
	for i, path := range paths {
		err := results[i].Err
		var taken time.Time
		if err == nil {
			taken, err = results[i].Info.Taken()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: read shooting time: %w", path, err))
		}
		shots[i] = shot{path, taken}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	slices.SortStableFunc(shots, func(a, b shot) int { return a.taken.Compare(b.taken) })
	sorted := make([]string, len(shots))
	for i, s := range shots {
		sorted[i] = s.path
	}
	return sorted, nil
}

// isInside reports whether path is, or would be, below the existing folder.
func isInside(path, folder string) (bool, error) {
	want, err := os.Stat(folder)
	if err != nil {
		return false, err
	}
	dir, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			dir = resolved
		}
		if info, err := os.Stat(dir); err == nil && os.SameFile(info, want) {
			return true, nil
		}
	}
}
