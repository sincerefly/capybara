package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/sincerefly/capybara/internal/pipeline"
	"github.com/sincerefly/capybara/internal/style"
)

const (
	presetTable = "preset" // in config.toml, holds a table per preset
	extendsKey  = "extends"
	styleKey    = "style"
	noStyle     = "none"
)

// notInPresets are the options of the command alone.
var notInPresets = []string{"input", "output", "overwrite"}

// settings are the options of a preset by name, as text.
type settings map[string]string

// builtInPresets can be replaced in config.toml.
var builtInPresets = map[string]settings{
	"share":   {styleKey: "melon", "width": "2048", "height": "2048", "to": "auto"},
	"archive": {"to": "avif", "quality": "85"},
}

func newPresetCommand(sequential *bool) *cobra.Command {
	var input, output string
	var overwrite bool

	cmd := &cobra.Command{
		Use:   "preset [name]...",
		Short: "Add a border, resize and convert photos in one step, as set up in config.toml.",
		Long: "Make photos as described by presets: add a border, then resize, then save, compressing only once.\n" +
			"Results of each preset go to a folder of its name in the output folder. Without a name, list all presets.\n\n" +
			"Presets share and archive are built in. Add or replace some with [preset.<name>] tables in config.toml,\n" +
			"which take the options below, and extends with the name of a preset to start from.\n" +
			"Options on the command line win over those of the presets.",
		Example: "  capybara preset\n  capybara preset share\n  capybara preset share archive -i photos -o output\n  capybara preset share --style none --width 1600",
		RunE: func(cmd *cobra.Command, names []string) error {
			v, err := readConfig()
			if err != nil {
				return err
			}
			all, err := loadPresets(v.GetStringMap(presetTable))
			if err != nil {
				return err
			}
			if len(names) == 0 {
				return listPresets(cmd.OutOrStdout(), all)
			}
			given := settings{}
			cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				if f.Changed && !slices.Contains(notInPresets, f.Name) {
					given[f.Name] = f.Value.String()
				}
			})
			opts := pipeline.PresetOptions{Inputs: []string{input}, Output: output, Overwrite: overwrite, Workers: workers(*sequential)}
			for _, name := range names {
				name = strings.ToLower(name) // as in config.toml
				if slices.ContainsFunc(opts.Presets, func(p pipeline.Preset) bool { return p.Name == name }) {
					continue
				}
				preset, err := newPreset(all, name, given)
				if err != nil {
					return err
				}
				opts.Presets = append(opts.Presets, preset)
			}
			return runLogged(cmd, func() error { return pipeline.ApplyPresets(cmd.Context(), opts) })
		},
	}
	bindInput(cmd, &input)
	cmd.Flags().StringVarP(&output, "output", "o", "output", "specify output folder, outside the input folder")
	bindOverwrite(cmd, &overwrite)
	// These are only parsed: newPreset applies them over the preset.
	var styleName string
	cmd.Flags().StringVar(&styleName, styleKey, "", "style of the border, or none")
	bindPreset(cmd.Flags(), &pipeline.Preset{})
	for _, s := range style.All() {
		cmd.Flags().AddFlagSet(styleFlags(s))
	}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if slices.Contains(notInPresets, f.Name) {
			return
		}
		// The defaults depend on the preset. Help leaves out these values.
		switch f.Value.Type() {
		case "int", "uint", "float64":
			f.DefValue = "0"
		default:
			f.DefValue = ""
		}
	})
	return cmd
}

func bindPreset(flags *pflag.FlagSet, p *pipeline.Preset) {
	flags.StringVarP(&p.To, "to", "t", "auto", "format to save: jpeg, png, webp, avif, or auto for the smaller of jpeg and png")
	bindSize(flags, &p.Size)
	flags.Float64VarP(&p.Quality, "quality", "q", 80, qualityUsage)
	flags.BoolVar(&p.KeepGPS, "keep-gps", false, keepGPSUsage)
}

// styleFlags returns the options of s as named in presets, where the width is
// that of the photo.
func styleFlags(s style.Style) *pflag.FlagSet {
	own := pflag.NewFlagSet("", pflag.ContinueOnError)
	s.BindFlags(own)
	flags := pflag.NewFlagSet("", pflag.ContinueOnError)
	own.VisitAll(func(f *pflag.Flag) {
		renamed := *f
		renamed.Shorthand = ""
		if f.Name == "width" {
			renamed.Name = "border-width"
		}
		flags.AddFlag(&renamed)
	})
	return flags
}

// loadPresets returns the built-in presets and those of the table of config.toml.
func loadPresets(table map[string]any) (map[string]settings, error) {
	all := maps.Clone(builtInPresets)
	for name, value := range table {
		if strings.ContainsFunc(name, func(r rune) bool {
			return r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) || name == "" {
			return nil, fmt.Errorf("config: preset name %q may only have letters, digits, - and _", name)
		}
		options, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("config: %q must be in a table such as [%s.share]", name, presetTable)
		}
		preset := settings{}
		for key, value := range options {
			switch value.(type) {
			case string, bool, int64, float64:
				preset[key] = fmt.Sprint(value)
			default:
				return nil, fmt.Errorf("config: preset %s: %s must be a text, a number, true or false", name, key)
			}
		}
		all[name] = preset
	}
	return all, nil
}

// resolve returns the settings of a preset along with those it extends.
func resolve(all map[string]settings, name string) (settings, error) {
	own, ok := all[name]
	if !ok {
		return nil, fmt.Errorf("no preset %q, there are %s; give photos with --input", name, strings.Join(slices.Sorted(maps.Keys(all)), ", "))
	}
	base := strings.ToLower(own[extendsKey])
	if base == "" {
		return own, nil
	}
	parent, ok := all[base]
	if !ok {
		return nil, fmt.Errorf("preset %s extends %q, which does not exist", name, base)
	}
	if parent[extendsKey] != "" {
		return nil, fmt.Errorf("preset %s extends %s, which extends another one itself; only one level is allowed", name, base)
	}
	resolved := parent.with(own)
	delete(resolved, extendsKey)
	return resolved, nil
}

// with returns s with other applied over it. Settings of s that make no sense
// any more are dropped: a size given the other way, and options of the style if
// other has another one.
func (s settings) with(other settings) settings {
	merged := maps.Clone(s)
	_, scale := other["scale"]
	_, width := other["width"]
	_, height := other["height"]
	if scale {
		delete(merged, "width")
		delete(merged, "height")
	}
	if width || height {
		delete(merged, "scale")
	}
	if name, ok := other[styleKey]; ok && name != s[styleKey] {
		for _, old := range style.All() {
			styleFlags(old).VisitAll(func(f *pflag.Flag) { delete(merged, f.Name) })
		}
	}
	maps.Copy(merged, other)
	return merged
}

// newPreset returns the preset called name, with the settings given applied over it.
func newPreset(all map[string]settings, name string, given settings) (pipeline.Preset, error) {
	preset := pipeline.Preset{Name: name}
	resolved, err := resolve(all, name)
	if err != nil {
		return preset, err
	}
	resolved = resolved.with(given)

	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	bindPreset(flags, &preset)
	styleName := strings.ToLower(cmp.Or(resolved[styleKey], noStyle))
	if styleName != noStyle {
		styles := style.All()
		i := slices.IndexFunc(styles, func(s style.Style) bool { return s.Spec().Name == styleName })
		if i < 0 {
			names := []string{noStyle}
			for _, s := range styles {
				names = append(names, s.Spec().Name)
			}
			return preset, fmt.Errorf("preset %s: no style %q, there are %s", name, styleName, strings.Join(names, ", "))
		}
		preset.Style = styles[i]
		flags.AddFlagSet(styleFlags(preset.Style))
	}

	var errs []error
	for _, key := range slices.Sorted(maps.Keys(resolved)) {
		if key == styleKey {
			continue
		}
		if flags.Lookup(key) == nil {
			errs = append(errs, fmt.Errorf("preset %s: no option %q with style %s", name, key, styleName))
		} else if err := flags.Set(key, resolved[key]); err != nil {
			errs = append(errs, fmt.Errorf("preset %s: %w", name, err))
		}
	}
	return preset, errors.Join(errs...)
}

func listPresets(out io.Writer, all map[string]settings) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		resolved, err := resolve(all, name)
		if err != nil {
			return err
		}
		var options []string
		for _, key := range slices.Sorted(maps.Keys(resolved)) {
			options = append(options, key+"="+resolved[key])
		}
		if _, err := fmt.Fprintf(w, "%s\t%s\n", name, strings.Join(options, " ")); err != nil {
			return err
		}
	}
	return w.Flush()
}
