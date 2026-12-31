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
	spec := s.Spec()

	cmd := &cobra.Command{
		Use:   spec.Name,
		Short: spec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts.Workers = min(maxWorkers, runtime.GOMAXPROCS(0))
			if *sequential {
				opts.Workers = 1
			}

			var attrs []any
			cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				attrs = append(attrs, f.Name, f.Value.String())
			})
			slog.Debug("parameter", attrs...)

			start := time.Now()
			if err := pipeline.Run(cmd.Context(), opts, s); err != nil {
				return err
			}
			slog.Info("finished", "cost", time.Since(start).Round(time.Millisecond))
			return nil
		},
	}
	cmd.Flags().StringVarP(&opts.Input, "input", "i", "input", "specify input folder")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "output", "specify output folder")
	s.BindFlags(cmd.Flags())
	return cmd
}
