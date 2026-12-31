package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/exif"
	"github.com/sincerefly/capybara/internal/rotate"
	"github.com/sincerefly/capybara/internal/tool"
)

type RotateOptions struct {
	Inputs  []string // folders or photos
	Output  string
	Angle   int  // clockwise as seen by the viewer, a multiple of 90; 0 only makes photos upright
	KeepGPS bool // keep the location along with the other shooting information
	Workers int
}

// Rotate saves every JPEG and PNG of opts.Inputs upright and turned by
// opts.Angle to opts.Output, without loss. JPEGs for which that is impossible
// keep their pixels and are marked as turned instead. Like Run, it continues
// after failures.
func Rotate(ctx context.Context, opts RotateOptions) error {
	angle, err := rotate.ParseAngle(opts.Angle)
	if err != nil {
		return err
	}
	if err := exif.Check(); err != nil {
		return err
	}
	photos, err := collect(opts.Inputs, opts.Output, extensions...)
	if err != nil || len(photos) == 0 {
		return err
	}
	for _, p := range photos {
		if compress.FormatOf(p.source) != compress.PNG {
			if err := tool.Jpegtran.Check(); err != nil {
				return err
			}
			break
		}
	}

	return forEach(ctx, opts.Workers, photos, func(p photo) error {
		note := ""
		_, _, _, err := saveTo(p.source, p.target, func() (_ string, err error) {
			note, err = rotatePhoto(ctx, p.source, p.target, angle, opts.KeepGPS)
			return p.target, err
		})
		if err != nil {
			return fmt.Errorf("%s: %w", p.source, err)
		}
		attrs := []any{"path", p.target}
		if note != "" {
			attrs = append(attrs, "note", note)
		}
		slog.Info("saved", attrs...)
		return nil
	})
}

func rotatePhoto(ctx context.Context, source, target string, angle int, keepGPS bool) (note string, err error) {
	marked, err := rotate.Read(source)
	if err != nil {
		return "", err
	}
	needed := marked.Turned(angle)
	left := rotate.Upright // to do by viewers
	switch {
	case needed == rotate.Upright:
		err = copyFile(source, target)
	case compress.FormatOf(source) == compress.PNG:
		err = rotate.PNG(source, target, needed)
	default:
		err = rotate.JPEG(ctx, source, target, needed)
		if errors.Is(err, rotate.ErrNotPerfect) {
			note = "only marked as turned, as its size does not allow turning it without loss"
			left = needed
			err = copyFile(source, target)
		}
	}
	if err != nil {
		return "", err
	}
	swapped := left == rotate.Upright && needed.SwapsSides()
	return note, exif.ReplaceTurned(source, target, exif.TurnOptions{KeepGPS: keepGPS, Orientation: int(left), Moved: left != needed, Swapped: swapped})
}
