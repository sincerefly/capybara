package cli

import (
	"log/slog"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/pipeline"
	"github.com/sincerefly/capybara/internal/style"
)

// maxWorkers bounds memory use: every worker holds several full-size bitmaps.
const maxWorkers = 10

func newStyleCommand(s style.Style, sequential *bool) *cobra.Command {
	var opts pipeline.Options
	var input string
	spec := s.Spec()

	cmd := &cobra.Command{
		Use:   spec.Name + " [photo or folder]...",
		Short: spec.Summary,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Inputs = inputs(args, input)
			opts.Workers = workers(*sequential)
			return runLogged(cmd, func() error { return pipeline.Run(cmd.Context(), opts, s) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder, outside the input folder")
	bindKeepGPS(cmd, &opts.KeepGPS)
	bindOverwrite(cmd, &opts.Overwrite)
	s.BindFlags(cmd.Flags())
	return cmd
}

func bindInput(cmd *cobra.Command, target *string) {
	cmd.Flags().StringVarP(target, "input", "i", "input", "specify input folder, or a single photo")
}

// inputs returns the photos and folders given as arguments, or else --input.
func inputs(args []string, input string) []string {
	if len(args) > 0 {
		return args
	}
	return []string{input}
}

func bindOverwrite(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "overwrite", false, "save again what exists in the output folder, skipped by default")
}

func bindKeepGPS(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "keep-gps", false, keepGPSUsage)
}

const keepGPSUsage = "keep the location in the saved photo, removed by default"

func workers(sequential bool) int {
	if sequential {
		return 1
	}
	return min(maxWorkers, runtime.GOMAXPROCS(0))
}

// runLogged logs the options of cmd, then how long run took.
func runLogged(cmd *cobra.Command, run func() error) error {
	var attrs []any
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		attrs = append(attrs, f.Name, f.Value.String())
	})
	slog.Debug("parameter", attrs...)

	start := time.Now()
	if err := run(); err != nil {
		return err
	}
	slog.Info("finished", "cost", time.Since(start).Round(time.Millisecond))
	return nil
}
