package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// readConfig returns the options from BORDER_* environment variables, then from
// config.toml in the working directory, the home directory or /etc/border.
func readConfig() (*viper.Viper, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("toml")
	v.AddConfigPath(".")
	if home, err := os.UserHomeDir(); err == nil {
		v.AddConfigPath(home)
	}
	v.AddConfigPath("/etc/border/")
	v.SetEnvPrefix("border")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err == nil {
		slog.Debug("using config file", "path", v.ConfigFileUsed())
	} else if _, missing := errors.AsType[viper.ConfigFileNotFoundError](err); !missing {
		return nil, fmt.Errorf("read config: %w", err)
	}
	return v, nil
}

// applyConfig fills the flags not given on the command line from readConfig.
//
// With a table, the flags of cmd itself are read from that table of the file
// and from BORDER_<TABLE>_*; global flags always stay at the top level. The
// table of presets holds no flags.
func applyConfig(cmd *cobra.Command, table string) error {
	v, err := readConfig()
	if err != nil {
		return err
	}

	var errs []error
	flags, own := cmd.Flags(), cmd.LocalNonPersistentFlags()
	flags.VisitAll(func(f *pflag.Flag) {
		key := f.Name
		if table != "" && own.Lookup(f.Name) != nil {
			if table == presetTable {
				return
			}
			key = table + "." + f.Name
		}
		if f.Changed || f.Name == "help" || !v.IsSet(key) {
			return
		}
		if err := flags.Set(f.Name, v.GetString(key)); err != nil {
			errs = append(errs, fmt.Errorf("config: %w", err))
		}
	})
	return errors.Join(errs...)
}
