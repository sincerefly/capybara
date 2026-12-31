package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// applyConfig fills the flags not given on the command line from BORDER_*
// environment variables, then from config.toml in the working directory, the
// home directory or /etc/border.
func applyConfig(flags *pflag.FlagSet) error {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("toml")
	v.AddConfigPath(".")
	if home, err := os.UserHomeDir(); err == nil {
		v.AddConfigPath(home)
	}
	v.AddConfigPath("/etc/border/")
	v.SetEnvPrefix("border")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err == nil {
		slog.Debug("using config file", "path", v.ConfigFileUsed())
	} else if _, missing := errors.AsType[viper.ConfigFileNotFoundError](err); !missing {
		return fmt.Errorf("read config: %w", err)
	}

	var errs []error
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Changed || f.Name == "help" || !v.IsSet(f.Name) {
			return
		}
		if err := flags.Set(f.Name, v.GetString(f.Name)); err != nil {
			errs = append(errs, fmt.Errorf("config: %w", err))
		}
	})
	return errors.Join(errs...)
}
