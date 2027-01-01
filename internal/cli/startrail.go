package cli

import (
	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newStarTrailCommand(sequential *bool) *cobra.Command {
	var opts pipeline.StarTrailOptions

	cmd := &cobra.Command{
		Use:   "startrail",
		Short: "Stack photos of the night sky into a star trail photo.",
		Long: "Stack photos taken from a fixed tripod into a star trail photo, keeping the brightest pixels.\n" +
			"Its options are read from the [startrail] table of config.toml and CAPYBARA_STARTRAIL_* variables.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.StarTrail(cmd.Context(), opts) })
		},
	}
	cmd.Flags().StringVarP(&opts.Input, "input", "i", "input", "specify input folder")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "startrail.jpg", "specify output file, outside the input folder")
	cmd.Flags().Float64VarP(&opts.Decay, "decay", "d", 1, "brightness kept by older stars at every photo, 0 to 1; below 1 trails fade out")
	cmd.Flags().StringVar(&opts.Sort, "sort", pipeline.SortName, `photo order: "name", or "time" to use the exif shooting time`)
	bindKeepGPS(cmd, &opts.KeepGPS)
	cmd.Flags().BoolVar(&opts.Overwrite, "overwrite", false, "replace the output file if it exists")
	return cmd
}
