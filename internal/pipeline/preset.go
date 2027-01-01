package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/style"
)

// Preset describes the photos to make from others. They are compressed only once.
type Preset struct {
	Name    string        // also of the folder for the results
	Style   style.Style   // nil for none
	Size    compress.Size // of the result, including what Style adds
	To      string        // format, as for Convert
	Quality float64       // SSIMULACRA2 score to keep, 0 to 100, except for PNG
	KeepGPS bool          // keep the location along with the other shooting information
}

type PresetOptions struct {
	Inputs  []string // folders or photos
	Output  string   // folder, gets one folder per preset
	Presets []Preset
	// Overwrite replaces results that exist. Otherwise their photos are skipped.
	Overwrite bool
	Workers   int
}

// ApplyPresets saves every photo of opts.Inputs once per preset. It checks all
// presets before it starts. Like Run, it continues after failures.
func ApplyPresets(ctx context.Context, opts PresetOptions) error {
	if err := exif.Check(); err != nil {
		return err
	}
	conversions := make([]conversion, len(opts.Presets))
	for i, p := range opts.Presets {
		c := conversion{to: compress.AutoName, style: p.Style, size: p.Size, quality: p.Quality, keepGPS: p.KeepGPS, overwrite: opts.Overwrite, workers: opts.Workers}
		var err error
		if !strings.EqualFold(p.To, compress.AutoName) {
			c.to, err = compress.ParseFormat(p.To)
		}
		if err := errors.Join(err, c.check()); err != nil {
			return fmt.Errorf("preset %s: %w", p.Name, err)
		}
		for _, input := range opts.Inputs {
			if err := checkOutside(filepath.Join(opts.Output, p.Name), input); err != nil {
				return err
			}
		}
		conversions[i] = c
	}

	photos, err := collect(opts.Inputs, opts.Output, convertExtensions...)
	if err != nil || len(photos) == 0 {
		return err
	}
	jobs := make([][]conversionJob, len(opts.Presets))
	var methods []compress.Method
	var dated []string // sources whose metadata a style needs
	for i, p := range opts.Presets {
		targets := slices.Clone(photos)
		for j := range targets {
			path, err := filepath.Rel(opts.Output, targets[j].target)
			if err != nil {
				return err
			}
			targets[j].target = filepath.Join(opts.Output, p.Name, path)
		}
		var needed []compress.Method
		if jobs[i], needed, err = conversions[i].plan(targets); err != nil {
			return err
		}
		methods = append(methods, needed...)
		if p.Style != nil && p.Style.Spec().NeedsExif {
			for _, j := range jobs[i] {
				dated = append(dated, j.source)
			}
		}
	}
	if err := compress.Check(methods); err != nil {
		return err
	}

	if len(dated) > 0 {
		slices.Sort(dated)
		dated = slices.Compact(dated)
		results, err := exif.Read(dated)
		if err != nil {
			return err
		}
		for _, jobs := range jobs {
			for i := range jobs {
				if at, found := slices.BinarySearch(dated, jobs[i].source); found {
					jobs[i].exif = results[at]
				}
			}
		}
	}

	var errs []error
	for i, p := range opts.Presets {
		if ctx.Err() != nil {
			break // already reported
		}
		if len(jobs[i]) == 0 {
			continue
		}
		slog.Info("applying", "preset", p.Name, "photos", len(jobs[i]))
		if err := conversions[i].run(ctx, jobs[i]); err != nil {
			errs = append(errs, fmt.Errorf("preset %s: %w", p.Name, err))
		}
	}
	return errors.Join(errs...)
}
