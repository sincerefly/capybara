package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newRotateCommand(sequential *bool) *cobra.Command {
	var opts pipeline.RotateOptions
	var input string
	var auto bool

	cmd := &cobra.Command{
		Use:   "rotate [photo or folder]...",
		Short: "Turn JPEG and PNG photos without loss.",
		Long: "Turn JPEG and PNG photos without loss: the photos and folders given, or else those of --input.\n" +
			"Its options are read from the [rotate] table of config.toml and BORDER_ROTATE_* variables.",
		Example: "  capybara rotate --by 90\n  capybara rotate a.jpg b.jpg --by -90\n  capybara rotate --auto",
		RunE: func(cmd *cobra.Command, args []string) error {
			if auto == (opts.Angle != 0) {
				return errors.New("give either --by with 90, 180 or 270, or --auto")
			}
			opts.Inputs = args
			if len(args) == 0 {
				opts.Inputs = []string{input}
			}
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Rotate(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	cmd.Flags().IntVar(&opts.Angle, "by", 0, "angle to turn clockwise: 90, 180 or 270, or -90 for counterclockwise")
	cmd.Flags().BoolVar(&auto, "auto", false, "only make photos upright that are marked as turned")
	bindKeepGPS(cmd, &opts.KeepGPS)
	return cmd
}
