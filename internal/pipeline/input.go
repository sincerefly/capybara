package pipeline

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// photo is a file to process, and where to save the result.
type photo struct {
	source, target string
}

// list returns the photos with one of the extensions below the folder input,
// to be saved to the same relative path below output, or input if it is a photo.
func list(input, output string, extensions ...string) ([]photo, error) {
	info, err := os.Stat(input)
	if err != nil {
		return nil, fmt.Errorf("load input: %w", err)
	}
	if !info.IsDir() {
		if !hasExtension(input, extensions) {
			return nil, fmt.Errorf("input %q must be a folder or a file ending in %s", input, strings.Join(extensions, ", "))
		}
		if err := checkOutside(output, input); err != nil {
			return nil, err
		}
		return []photo{{input, filepath.Join(output, filepath.Base(input))}}, nil
	}
	paths, err := find(input, extensions...)
	if err != nil {
		return nil, fmt.Errorf("load input: %w", err)
	}
	photos := make([]photo, len(paths))
	for i, path := range paths {
		photos[i] = photo{filepath.Join(input, path), filepath.Join(output, path)}
	}
	return photos, nil
}

// collect lists the photos of all inputs. It fails if output is in an input
// folder, or if two photos would be saved to the same file.
func collect(inputs []string, output string, extensions ...string) ([]photo, error) {
	var all []photo
	for _, input := range inputs {
		photos, err := list(input, output, extensions...)
		if err != nil {
			return nil, err
		}
		if err := checkOutside(output, input); err != nil {
			return nil, err
		}
		if len(photos) == 0 {
			slog.Warn("no photos found", "input", input)
		}
		all = append(all, photos...)
	}
	return all, checkTargets(all)
}

// pending returns the photos still to be saved: all if overwrite is set, or else
// those whose target, with any of the extensions if given, does not exist. It
// logs how many it leaves out.
func pending(photos []photo, overwrite bool, extensions ...string) []photo {
	if overwrite {
		return photos
	}
	if len(extensions) == 0 {
		extensions = []string{""}
	}
	var left []photo
	for _, p := range photos {
		if slices.ContainsFunc(extensions, func(extension string) bool { return exists(p.target + extension) }) {
			slog.Debug("skipped, as its result exists", "path", p.source)
			continue
		}
		left = append(left, p)
	}
	if skipped := len(photos) - len(left); skipped > 0 {
		slog.Warn("skipped photos whose results exist", "photos", skipped, "hint", "--overwrite saves them again")
	}
	return left
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// checkTargets fails if two photos would be saved to the same file.
func checkTargets(photos []photo) error {
	sources := map[string]string{} // by target
	for _, p := range photos {
		key := strings.ToLower(p.target) // many file systems ignore case
		if other, taken := sources[key]; taken {
			return errors.New(other + " and " + p.source + " would both be saved as " + p.target + ", rename one of them")
		}
		sources[key] = p.source
	}
	return nil
}

// checkOutside rejects an output folder in the input folder, or the one of the
// input photo: originals would be overwritten, or results processed again.
func checkOutside(output, input string) error {
	if info, err := os.Stat(input); err != nil {
		return err
	} else if !info.IsDir() {
		folder, err := os.Stat(filepath.Dir(input))
		if err != nil {
			return err
		}
		if out, err := os.Stat(output); err == nil && os.SameFile(folder, out) {
			return fmt.Errorf("output %q must be another folder than that of %q", output, input)
		}
		return nil
	}
	if inside, err := isInside(filepath.Join(output, "photo"), input); err != nil {
		return err
	} else if inside {
		return fmt.Errorf("output %q must be outside the input folder %q", output, input)
	}
	return nil
}
