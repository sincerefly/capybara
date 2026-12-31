package cli

import (
	"cmp"
	"fmt"
	"runtime/debug"
)

// version is set by release builds: -ldflags "-X .../internal/cli.version=v1.2.3".
var version string

func versionString() string {
	v, commit, date := version, "unknown", "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		v = cmp.Or(v, info.Main.Version)
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				commit = s.Value
			case "vcs.time":
				date = s.Value
			}
		}
	}
	return fmt.Sprintf("capybara %s (%s %s)", cmp.Or(v, "(devel)"), commit, date)
}
