// Package panorama joins overlapping photos with OpenCV, which uv runs.
package panorama

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/sincerefly/capybara/internal/tool"
)

//go:embed stitch.py
var script []byte

var uv = tool.Tool{
	Name:    "uv",
	MacOS:   "brew install uv",
	Website: "https://docs.astral.sh/uv/getting-started/installation/",
}

// uvArgs run Python with what stitch.py needs. They are not in the script, as uv
// would then install them again for every path the script is saved to.
var uvArgs = []string{
	"run", "--quiet", "--no-project",
	"--python", ">=3.11,<3.14", // that numpy has ready builds for
	"--with", "numpy==2.2.6",
	"--with", "opencv-python-headless==5.1.0.95",
	"python",
}

// Check returns an error explaining how to install uv if it is not on the PATH.
func Check() error { return uv.Check() }

// Request is described in stitch.py.
type Request struct {
	Photos  []string  `json:"photos"`
	Focals  []float64 `json:"focals"`
	Crop    bool      `json:"crop"`
	Preview bool      `json:"preview"`
	Output  string    `json:"output"`
}

// MissingError holds the indexes of photos that do not fit to the others.
type MissingError []int

func (e MissingError) Error() string {
	return fmt.Sprintf("%d photos do not fit to the others", len(e))
}

// Stitch writes the panorama of r.Photos to r.Output. All paths must be absolute.
func Stitch(ctx context.Context, r Request) error {
	dir, err := os.MkdirTemp("", "capybara-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	program, request := filepath.Join(dir, "stitch.py"), filepath.Join(dir, "request.json")
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := errors.Join(os.WriteFile(program, script, 0o600), os.WriteFile(request, data, 0o600)); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, uv.Name, slices.Concat(uvArgs, []string{program, request})...)
	// uv passes an interrupt on to Python, but could not do so if killed.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err() // rather than the traceback of Python
	}
	if err != nil {
		return fmt.Errorf("stitch: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	var result struct {
		Missing []int `json:"missing"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return fmt.Errorf("stitch: %w", err)
	}
	if len(result.Missing) > 0 {
		return MissingError(result.Missing)
	}
	return nil
}
