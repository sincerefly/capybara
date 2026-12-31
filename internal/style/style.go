// Package style implements the photo styles.
//
// To add one, implement Style in a new file and list it in All; the command
// line, configuration and batch processing are derived from it.
package style

import (
	"image"

	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/exif"
)

// Photo is a decoded, upright photo. Exif is empty unless the style needs it.
type Photo struct {
	Image image.Image
	Exif  exif.Info
}

// Spec describes a style to the command line and the pipeline.
type Spec struct {
	Name      string // subcommand name
	Summary   string
	NeedsExif bool
}

// Style turns a photo into its decorated version.
type Style interface {
	Spec() Spec
	// BindFlags registers the options of the style, with their defaults.
	BindFlags(flags *pflag.FlagSet)
	// Render must be safe for concurrent use.
	Render(photo Photo) (image.Image, error)
}

// All returns a fresh instance of every style.
func All() []Style {
	return []Style{
		&Simple{},
		&TextBottom{},
		&Melon{},
		&Pineapple{},
		&Durian{},
	}
}
