// Package tool runs the external programs capybara relies on.
package tool

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
)

// Tool is a program the user installs.
type Tool struct {
	Name    string
	MacOS   string // command that installs it
	Debian  string // command that installs it, empty if there is no package
	Website string
}

// Check returns an error explaining how to install the tool if it is not on the PATH.
func (t Tool) Check() error {
	_, err := exec.LookPath(t.Name)
	if err == nil {
		return nil
	}
	help := "\n  macOS:          " + t.MacOS
	if t.Debian != "" {
		help += "\n  Debian/Ubuntu:  " + t.Debian
	}
	return fmt.Errorf("%s is required: %w%s\n  others:         %s", t.Name, err, help, t.Website)
}

// Run runs cmd, and returns what it printed if it fails.
func Run(cmd *exec.Cmd) error {
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(cmd.Path), err, bytes.TrimSpace(output))
	}
	return nil
}
