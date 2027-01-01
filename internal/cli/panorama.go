package cli

import (
	"github.com/spf13/cobra"

	"github.com/sincerefly/capybara/internal/pipeline"
)

func newPanoramaCommand(sequential *bool) *cobra.Command {
	var opts pipeline.PanoramaOptions
	var input string

	cmd := &cobra.Command{
		Use:   "panorama [photo or folder]...",
		Short: "Join overlapping photos into a panorama.",
		Long: "Join photos taken from one spot into a panorama: the photos and folders given, or else those of --input.\n" +
			"Neighbors should share about a third of the picture. They are found by shooting time first.\n" +
			"Its options are read from the [panorama] table of config.toml and CAPYBARA_PANORAMA_* variables.",
		Example: "  capybara panorama a.heic b.heic c.heic --preview\n  capybara panorama a.heic b.heic c.heic\n  capybara panorama -i photos -o wide.avif --width 8000",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Panorama(cmd.Context(), opts) })
		},
	}
	cmd.Flags().StringVarP(&input, "input", "i", "input", "specify input folder")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "panorama.jpg", "specify output file: .jpg, .png, .webp or .avif")
	cmd.Flags().BoolVar(&opts.NoCrop, "no-crop", false, "keep everything in the photos, with an uneven border that is transparent or, for jpeg, white")
	cmd.Flags().BoolVar(&opts.Preview, "preview", false, "only save a small preview, as panorama-preview.jpg beside the output, replacing the last one")
	bindSize(cmd.Flags(), &opts.Size)
	cmd.Flags().Float64VarP(&opts.Quality, "quality", "q", 80, qualityUsage)
	bindKeepGPS(cmd, &opts.KeepGPS)
	cmd.Flags().BoolVar(&opts.Overwrite, "overwrite", false, "replace the output file if it exists")
	return cmd
}
