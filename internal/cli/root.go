// Package cli wires the styles into the capybara command line.
package cli

import (
	"context"
	"log/slog"
	"os"
	"time"

	"charm.land/log/v2"
	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/style"
)

// Execute installs the process logger and runs the command given in os.Args.
func Execute(ctx context.Context) error {
	logger := log.NewWithOptions(os.Stderr, log.Options{
		ReportTimestamp: true,
		TimeFormat:      time.Kitchen,
		Prefix:          "Capybara 🍪 ",
	})
	slog.SetDefault(slog.New(logger))
	return newRootCommand(func() { logger.SetLevel(log.DebugLevel) }).ExecuteContext(ctx)
}

func newRootCommand(enableDebug func()) *cobra.Command {
	var debug, sequential bool

	root := &cobra.Command{
		Use:           "capybara",
		Short:         "Add Borders to Images in Bulk",
		Long:          "A command-line tool to add simple borders and annotate photo information such as camera model, manufacturer, focal length, lens, etc.",
		Version:       versionString(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("{{.Version}}\n")
	root.PersistentFlags().BoolVar(&debug, "debug", false, "enables detailed logging for debugging.")
	root.PersistentFlags().BoolVar(&sequential, "no-parallelism", false, "disables parallel processing, without goroutine.")

	// prepare must run before any command that has options.
	prepare := func(table string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, _ []string) error {
			if err := applyConfig(cmd, table); err != nil {
				return err
			}
			if debug {
				enableDebug()
			}
			return nil
		}
	}

	styles := &cobra.Command{
		Use:   "style",
		Short: "To batch add borders to images.",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },

		PersistentPreRunE: prepare(""),
	}
	for _, s := range style.All() {
		styles.AddCommand(newStyleCommand(s, &sequential))
	}

	trail := newStarTrailCommand(&sequential)
	trail.PreRunE = prepare("startrail")

	panorama := newPanoramaCommand(&sequential)
	panorama.PreRunE = prepare("panorama")

	compress := newCompressCommand(&sequential)
	compress.PreRunE = prepare("compress")

	convert := newConvertCommand(&sequential)
	convert.PreRunE = prepare("convert")

	rotate := newRotateCommand(&sequential)
	rotate.PreRunE = prepare("rotate")

	flip := newFlipCommand(&sequential)
	flip.PreRunE = prepare("flip")

	resize := newResizeCommand(&sequential)
	resize.PreRunE = prepare("resize")

	preset := newPresetCommand(&sequential)
	preset.PreRunE = prepare(presetTable)

	root.AddCommand(styles, preset, trail, panorama, compress, convert, resize, rotate, flip, &cobra.Command{
		Use:   "version",
		Short: "Print the version number",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, _ []string) { cmd.Println(cmd.Root().Version) },
	})
	root.SetOut(os.Stdout)
	return root
}
