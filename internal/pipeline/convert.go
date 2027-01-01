package pipeline

import (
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
	Workers int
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
	how := conversion{to: to, size: opts.Size, quality: opts.Quality, keepGPS: opts.KeepGPS, workers: opts.Workers}
	if err := how.check(); err != nil {
		return err
	}
	photos, err := collect(opts.Inputs, opts.Output, extensions...)
	if err != nil || len(photos) == 0 {
		return err
	}
	jobs, methods, err := how.plan(photos)
	if err != nil {
		return err
	}
	if err := compress.Check(methods); err != nil {
		return err
	}
	return how.run(ctx, jobs)
}

// conversion says how to save photos.
type conversion struct {
	to      compress.Format // as for convert
	style   style.Style     // nil for none
	size    compress.Size   // of the result, including what style adds
	quality float64
	keepGPS bool
	workers int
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

// plan chooses what to do with each of photos, and returns the methods that
// takes. It adapts the extensions of their targets.
func (c *conversion) plan(photos []photo) ([]conversionJob, []compress.Method, error) {
	jobs := make([]conversionJob, len(photos))
	var methods []compress.Method
	for i := range photos {
		p := &photos[i]
		from, to := compress.FormatOf(p.source), c.to
		if to == compress.AutoName {
			c.workers = min(c.workers, maxLossyWorkers)
			p.target = strings.TrimSuffix(p.target, filepath.Ext(p.target)) // extension to be chosen
			auto := compress.ChooseAuto(p.source)
			jobs[i] = conversionJob{photo: *p, from: from, auto: &auto}
			methods = append(methods, auto.Method())
			continue
		}
		if to == "" {
			if to = from; to == compress.HEIC {
				return nil, nil, fmt.Errorf("%s is a HEIC photo, which can only be saved in another format; use convert", p.source)
			}
		}
		if compress.FormatOfName(p.target) != to {
			p.target = strings.TrimSuffix(p.target, filepath.Ext(p.target)) + to.Extension()
		}
		jobs[i] = conversionJob{photo: *p, from: from}
		if from != to || !c.size.IsZero() || c.style != nil {
			method := compress.ChooseConversion(p.source, to)
			jobs[i].method = &method
			methods = append(methods, method)
		}
		if to != compress.PNG {
			c.workers = min(c.workers, maxLossyWorkers)
		}
	}
	return jobs, methods, checkTargets(photos)
}

func (c *conversion) run(ctx context.Context, jobs []conversionJob) error {
	var before, after atomic.Int64
	err := forEach(ctx, c.workers, jobs, func(j conversionJob) error {
		copied := j.method == nil && j.auto == nil
		how := compress.Options{Quality: c.quality, Size: c.size}
		if c.style != nil {
			how.Render = func(path string) (image.Image, error) { return render(path, c.style, j.exif) }
		}
		target, from, to, err := saveTo(j.source, j.target, func() (target string, err error) {
			target = j.target
			switch {
			case j.auto != nil:
				// The dot keeps names like a.b.heic whole.
				target, err = j.auto.Run(ctx, j.target+".", how)
			case j.method != nil:
				err = j.method.Run(ctx, j.source, j.target, how)
			}
			if copied = copied || errors.Is(err, compress.ErrUnchanged); err != nil && !copied {
				return target, err
			}
			switch {
			case copied:
				if j.auto != nil {
					target = j.target + j.from.Extension()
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

// saveTo runs save, which creates target or the file it returns, and returns
// that file and the sizes of source and it. It leaves no file if save fails, as
// that may still hold the location.
func saveTo(source, target string, save func() (string, error)) (saved string, from, to int64, err error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", 0, 0, err
	}
	defer func() {
		if err != nil && saved != "" {
			_ = os.Remove(saved)
		}
	}()
	if saved, err = save(); err != nil {
		return saved, 0, 0, err
	}
	before, err := os.Stat(source)
	if err != nil {
		return saved, 0, 0, err
	}
	after, err := os.Stat(saved)
	if err != nil {
		return saved, 0, 0, err
	}
	return saved, before.Size(), after.Size(), nil
}
