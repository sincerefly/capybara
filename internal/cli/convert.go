package cli

import (
	"strconv"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/compress"
	"github.com/sincerefly/capybara/internal/pipeline"
)

func newConvertCommand(sequential *bool) *cobra.Command {
	var opts pipeline.ConvertOptions
	var input string

	cmd := &cobra.Command{
		Use:   "convert [photo or folder]...",
		Short: "Convert photos to JPEG, PNG, WebP or AVIF, also from HEIC and SVG.",
		Long: "Convert JPEG, PNG, HEIC, WebP, AVIF and SVG images to JPEG, PNG, WebP or AVIF: the photos and\n" +
			"folders given, or else those of --input. It can resize them in the same step.\n" +
			"Its options are read from the [convert] table of config.toml and CAPYBARA_CONVERT_* variables.",
		Example: "  capybara convert --to jpeg\n  capybara convert --to auto\n  capybara convert --to avif --width 2048 --height 2048\n  capybara convert logo.svg --to png --width 1024",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Convert(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	cmd.Flags().StringVarP(&opts.To, "to", "t", "", "format to save: jpeg, png, webp, avif, or auto for the smaller of jpeg and png")
	bindConversion(cmd, &opts)
	return cmd
}

func newResizeCommand(sequential *bool) *cobra.Command {
	var opts pipeline.ConvertOptions
	var input string

	cmd := &cobra.Command{
		Use:   "resize [photo or folder]...",
		Short: "Make photos smaller or larger, in pixels or percent.",
		Long: "Resize JPEG, PNG, WebP and AVIF photos: the photos and folders given, or else those of --input.\n" +
			"Photos keep their proportions: with both --width and --height, they fit into that box.\n" +
			"Its options are read from the [resize] table of config.toml and CAPYBARA_RESIZE_* variables.",
		Example: "  capybara resize --scale 50%\n  capybara resize --width 2048 --height 2048\n  capybara resize a.jpg b.jpg --width 1600",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Resize(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	bindConversion(cmd, &opts)
	return cmd
}

func bindConversion(cmd *cobra.Command, opts *pipeline.ConvertOptions) {
	bindSize(cmd.Flags(), &opts.Size)
	cmd.Flags().Float64VarP(&opts.Quality, "quality", "q", 80, qualityUsage)
	bindKeepGPS(cmd, &opts.KeepGPS)
	bindOverwrite(cmd, &opts.Overwrite)
}

const qualityUsage = "visual quality to keep, a SSIMULACRA2 score from 0 to 100, except for png"

func bindSize(flags *pflag.FlagSet, size *compress.Size) {
	flags.Var((*scale)(&size.Scale), "scale", `new size relative to the old one, like "50%" or "0.5"`)
	flags.IntVar(&size.Width, "width", 0, "largest width in pixels")
	flags.IntVar(&size.Height, "height", 0, "largest height in pixels")
	flags.BoolVar(&size.Enlarge, "enlarge", false, "also enlarge photos smaller than --width and --height")
}

// scale is a flag for compress.Size.Scale.
type scale float64

func (s *scale) Type() string { return "scale" }

func (s *scale) String() string {
	if *s == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(*s)*100, 'g', 6, 64) + "%"
}

func (s *scale) Set(text string) error {
	value, err := compress.ParseScale(text)
	*s = scale(value)
	return err
}
