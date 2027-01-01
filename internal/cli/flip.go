package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newFlipCommand(sequential *bool) *cobra.Command {
	var opts pipeline.RotateOptions
	var input string
	var horizontal, vertical bool

	cmd := &cobra.Command{
		Use:   "flip [photo or folder]...",
		Short: "Mirror JPEG and PNG photos without loss.",
		Long: "Mirror JPEG and PNG photos without loss: the photos and folders given, or else those of --input.\n" +
			"Its options are read from the [flip] table of config.toml and CAPYBARA_FLIP_* variables.",
		Example: "  capybara flip --horizontal\n  capybara flip a.jpg b.jpg --vertical",
		RunE: func(cmd *cobra.Command, args []string) error {
			if horizontal == vertical {
				return errors.New("give either --horizontal or --vertical; for both, use capybara rotate --by 180")
			}
			opts.Mirror = true
			if vertical {
				opts.Angle = 180
			}
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Rotate(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	cmd.Flags().BoolVar(&horizontal, "horizontal", false, "swap left and right")
	cmd.Flags().BoolVar(&vertical, "vertical", false, "swap top and bottom")
	bindKeepGPS(cmd, &opts.KeepGPS)
	bindOverwrite(cmd, &opts.Overwrite)
	return cmd
}
