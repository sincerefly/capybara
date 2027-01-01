package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/style"
)

type ConvertOptions struct {
	Inputs  []string // folders or photos
	Output  string   // folder
	To      string   // format, see compress.ParseFormat, or compress.AutoName; not for Resize
	Size    compress.Size
	Quality float64 // SSIMULACRA2 score to keep, 0 to 100, except for PNG
	KeepGPS bool    // keep the location along with the other shooting information
	// Overwrite replaces results that exist. Otherwise their photos are skipped.
	Overwrite bool
	Workers   int
}

// Convert saves every photo of opts.Inputs in another format to opts.Output,
// and in another size if opts.Size says so. Photos that already have the format
// and size keep their image data. Like Run, it continues after failures.
func Convert(ctx context.Context, opts ConvertOptions) error {
	if strings.EqualFold(opts.To, compress.AutoName) {
		return convert(ctx, opts, compress.AutoName, convertExtensions...)
	}
	to, err := compress.ParseFormat(opts.To)
	if err != nil {
		return err
	}
	return convert(ctx, opts, to, convertExtensions...)
}

// Resize is like Convert, but photos keep their format.
func Resize(ctx context.Context, opts ConvertOptions) error {
	if opts.Size.IsZero() {
		return errors.New("give a scale, width or height")
	}
	return convert(ctx, opts, "", ".jpg", ".jpeg", ".png", ".webp", ".avif")
}

// convert saves photos as to, or if that is empty, in their own format, or in
// the best one if it is compress.AutoName.
func convert(ctx context.Context, opts ConvertOptions, to compress.Format, extensions ...string) error {
	if err := exif.Check(); err != nil {
		return err
	}
	how := conversion{to: to, size: opts.Size, quality: opts.Quality, keepGPS: opts.KeepGPS, overwrite: opts.Overwrite, workers: opts.Workers}
	if err := how.check(); err != nil {
		return err
	}
	photos, err := collect(opts.Inputs, opts.Output, extensions...)
	if err != nil || len(photos) == 0 {
		return err
	}
	jobs, methods, err := how.plan(photos)
	if err != nil || len(jobs) == 0 {
		return err
	}
	if err := compress.Check(methods); err != nil {
		return err
	}
	return how.run(ctx, jobs)
}

// conversion says how to save photos.
type conversion struct {
	to        compress.Format // as for convert
	style     style.Style     // nil for none
	size      compress.Size   // of the result, including what style adds
	quality   float64
	keepGPS   bool
	overwrite bool
	workers   int
}

type conversionJob struct {
	photo
	exif   exif.Result // only if the style needs it
	from   compress.Format
	method *compress.Method // nil to copy, or if auto is set
	auto   *compress.Auto
}

func (c conversion) check() error {
	if err := checkQuality(c.quality); err != nil {
		return err
	}
	return c.size.Check()
}

// plan chooses what to do with each of photos still to be saved, and returns the
// methods that takes. It adapts the extensions of their targets.
func (c *conversion) plan(photos []photo) ([]conversionJob, []compress.Method, error) {
	auto := c.to == compress.AutoName
	for i := range photos {
		p := &photos[i]
		to := c.to
		if to == "" {
			if to = compress.FormatOf(p.source); to == compress.HEIC {
				return nil, nil, fmt.Errorf("%s is a HEIC photo, which can only be saved in another format; use convert", p.source)
			}
		}
		if auto {
			p.target = strings.TrimSuffix(p.target, filepath.Ext(p.target)) // extension to be chosen
		} else if compress.FormatOfName(p.target) != to {
			p.target = strings.TrimSuffix(p.target, filepath.Ext(p.target)) + to.Extension()
		}
	}
	if err := checkTargets(photos); err != nil {
		return nil, nil, err
	}
	if auto {
		photos = pending(photos, c.overwrite, compress.JPEG.Extension(), compress.PNG.Extension())
	} else {
		photos = pending(photos, c.overwrite)
	}

	jobs := make([]conversionJob, len(photos))
	var methods []compress.Method
	for i, p := range photos {
		from := compress.FormatOf(p.source)
		to := cmp.Or(c.to, from)
		jobs[i] = conversionJob{photo: p, from: from}
		if auto {
			choice := compress.ChooseAuto(p.source)
			jobs[i].auto = &choice
			methods = append(methods, choice.Method())
		} else if from != to || !c.size.IsZero() || c.style != nil {
			method := compress.ChooseConversion(p.source, to)
			jobs[i].method = &method
			methods = append(methods, method)
		}
		if to != compress.PNG {
			c.workers = min(c.workers, maxLossyWorkers)
		}
	}
	return jobs, methods, nil
}

func (c *conversion) run(ctx context.Context, jobs []conversionJob) error {
	var before, after atomic.Int64
	err := forEach(ctx, c.workers, jobs, func(j conversionJob) error {
		copied := j.method == nil && j.auto == nil
		how := compress.Options{Quality: c.quality, Size: c.size}
		if c.style != nil {
			how.Render = func(path string) (image.Image, error) { return render(path, c.style, j.exif) }
		}
		target, from, to, err := saveTo(j.source, j.target, func(path string) (target string, err error) {
			target = path
			switch {
			case j.auto != nil:
				// The dot keeps names like a.b.heic whole.
				target, err = j.auto.Run(ctx, path+".", how)
			case j.method != nil:
				err = j.method.Run(ctx, j.source, path, how)
			}
			if copied = copied || errors.Is(err, compress.ErrUnchanged); err != nil && !copied {
				return target, err
			}
			switch {
			case copied:
				if j.auto != nil {
					target = path + j.from.Extension()
				}
				return target, copyPhoto(j.source, target, c.keepGPS)
			case j.from == compress.SVG: // a drawing
				return target, nil
			case c.style != nil:
				return target, exif.Copy(j.source, target, exif.CopyOptions{KeepGPS: c.keepGPS})
			}
			return target, exif.CopyUpright(j.source, target, c.keepGPS)
		})
		if err != nil {
			return fmt.Errorf("%s: %w", j.source, err)
		}
		before.Add(from)
		after.Add(to)
		attrs := []any{"path", target, "size", sizeChange(from, to)}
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

// saveTo runs save, which creates the file it is given or one beside it, and
// returns that file. Only then it is moved to the folder of target, replacing an
// old result: an unfinished file would be taken for a result later, and may
// still hold the location. saveTo returns the final path, and the sizes of
// source and it.
func saveTo(source, target string, save func(target string) (string, error)) (saved string, from, to int64, err error) {
	folder := filepath.Dir(target)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", 0, 0, err
	}
	dir, err := os.MkdirTemp(folder, ".capybara-")
	if err != nil {
		return "", 0, 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	finished, err := save(filepath.Join(dir, filepath.Base(target)))
	if err != nil {
		return "", 0, 0, err
	}
	before, err := os.Stat(source)
	if err != nil {
		return "", 0, 0, err
	}
	after, err := os.Stat(finished)
	if err != nil {
		return "", 0, 0, err
	}
	saved = filepath.Join(folder, filepath.Base(finished))
	return saved, before.Size(), after.Size(), os.Rename(finished, saved)
}
