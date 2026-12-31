package pipeline

import (
	"image"
	"log/slog"

	"github.com/sincerefly/capybara/internal/exif"
)

// exifCopier returns a function copying shooting information from a source
// photo to the saved result. Without exiftool, or if copying fails, the result
// is still usable, so that is only a warning.
func exifCopier(opts exif.CopyOptions) func(source, target string, size image.Point) {
	if !exif.Installed() {
		slog.Warn("saving without shooting information, install exiftool to keep it", "url", "https://exiftool.org/")
		return func(string, string, image.Point) {}
	}
	return func(source, target string, size image.Point) {
		opts := opts
		opts.Size = size
		if err := exif.Copy(source, target, opts); err != nil {
			slog.Warn("saved without shooting information", "path", target, "err", err)
		}
	}
}
