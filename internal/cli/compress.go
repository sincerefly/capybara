package cli

import (
	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newCompressCommand(sequential *bool) *cobra.Command {
	var opts pipeline.CompressOptions
	var input string

	cmd := &cobra.Command{
		Use:   "compress [photo or folder]...",
		Short: "Make JPEG and PNG photos smaller.",
		Long: "Make JPEG and PNG photos smaller, with slimdeer, or without any loss with jpegtran and oxipng:\n" +
			"the photos and folders given, or else those of --input.\n" +
			"Its options are read from the [compress] table of config.toml and CAPYBARA_COMPRESS_* variables.",
		Example: "  capybara compress\n  capybara compress a.png b.jpg --quality 90",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Compress(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	cmd.Flags().Float64VarP(&opts.Quality, "quality", "q", 80, "visual quality to keep, a SSIMULACRA2 score from 0 to 100: 70 is high, 90 looks identical")
	cmd.Flags().BoolVar(&opts.Lossless, "lossless", false, "keep every pixel, ignoring the quality; saves much less")
	bindKeepGPS(cmd, &opts.KeepGPS)
	bindOverwrite(cmd, &opts.Overwrite)
	return cmd
}
