package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// readConfig returns the options from CAPYBARA_* environment variables, then from
// config.toml in the working directory, the home directory or /etc/capybara.
func readConfig() (*viper.Viper, error) {
	v := viper.New()
	v.SetEnvPrefix("capybara")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()

	folders := []string{"."}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, home)
	}
	// Viper would also pick up files such as config.json, which belong to other programs.
	for _, folder := range append(folders, "/etc/capybara") {
		path := filepath.Join(folder, "config.toml")
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		slog.Debug("using config file", "path", path)
		break
	}
	return v, nil
}

// applyConfig fills the flags not given on the command line from readConfig.
//
// With a table, the flags of cmd itself are read from that table of the file
// and from CAPYBARA_<TABLE>_*; global flags always stay at the top level. The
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
