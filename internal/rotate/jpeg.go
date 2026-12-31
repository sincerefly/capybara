package rotate

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/sincerefly/capybara/internal/tool"
)

// ErrNotPerfect means that a JPEG cannot be turned without loss, as it does not
// consist of whole blocks.
var ErrNotPerfect = errors.New("photo does not consist of whole blocks")

var jpegtranArgs = map[Orientation][]string{
	Upright:        nil,
	FlipHorizontal: {"-flip", "horizontal"},
	Rotate180:      {"-rotate", "180"},
	FlipVertical:   {"-flip", "vertical"},
	Transpose:      {"-transpose"},
	Rotate90:       {"-rotate", "90"},
	Transverse:     {"-transverse"},
	Rotate270:      {"-rotate", "270"},
}

// JPEG saves source to target, turned by o and without metadata.
func JPEG(ctx context.Context, source, target string, o Orientation) error {
	// Absolute paths cannot be mistaken for options.
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	args := append([]string{"-copy", "none", "-optimize", "-progressive", "-perfect"}, jpegtranArgs[o]...)
	err = tool.Run(exec.CommandContext(ctx, tool.Jpegtran.Name, append(args, "-outfile", target, source)...))
	if err != nil && strings.Contains(err.Error(), "not perfect") {
		return ErrNotPerfect
	}
	return err
}
