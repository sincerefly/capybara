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
	Mirror  bool // flip from left to right, before turning
	Angle   int  // clockwise as seen by the viewer, a multiple of 90; 0 only makes photos upright
	KeepGPS bool // keep the location along with the other shooting information
	// Overwrite replaces results that exist. Otherwise their photos are skipped.
	Overwrite bool
	Workers   int
}

// Rotate saves every JPEG and PNG of opts.Inputs upright, flipped if
// opts.Mirror is set, and turned by opts.Angle to opts.Output, without loss.
// JPEGs for which that is impossible keep their pixels and are marked instead. Like Run, it continues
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
	if err != nil {
		return err
	}
	if photos = pending(photos, opts.Overwrite); len(photos) == 0 {
		return nil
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
		_, _, _, err := saveTo(p.source, p.target, func(target string) (_ string, err error) {
			note, err = rotatePhoto(ctx, p.source, target, opts.Mirror, angle, opts.KeepGPS)
			return target, err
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

func rotatePhoto(ctx context.Context, source, target string, mirror bool, angle int, keepGPS bool) (note string, err error) {
	marked, err := rotate.Read(source)
	if err != nil {
		return "", err
	}
	if mirror {
		marked = marked.Mirrored()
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
			note = "only marked to be shown this way, as its size does not allow moving the pixels without loss"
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
