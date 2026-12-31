package cli

import (
	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newConvertCommand(sequential *bool) *cobra.Command {
	var opts pipeline.ConvertOptions

	cmd := &cobra.Command{
		Use:   "convert",
		Short: "Convert photos to JPEG, PNG, WebP or AVIF, also from HEIC.",
		Long: "Convert JPEG, PNG, HEIC, WebP and AVIF photos to JPEG, PNG, WebP or AVIF.\n" +
			"Its options are read from the [convert] table of config.toml and BORDER_CONVERT_* variables.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Convert(cmd.Context(), opts) })
		},
	}
	cmd.Flags().StringVarP(&opts.Input, "input", "i", "input", "specify input folder")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	cmd.Flags().StringVarP(&opts.To, "to", "t", "", "format to save: jpeg, png, webp or avif")
	cmd.Flags().Float64VarP(&opts.Quality, "quality", "q", 80, "visual quality to keep, a SSIMULACRA2 score from 0 to 100, except for png")
	bindKeepGPS(cmd, &opts.KeepGPS)
	return cmd
}
