package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/exif"
)

func TestResultsKeepShootingInformation(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	source := filepath.Join(in, "a.jpg")
	writePhoto(t, source, 8)
	output, err := exec.Command("exiftool", "-overwrite_original", "-Model=X100", "-ExposureTime=30", source).CombinedOutput()
	require.NoError(t, err, string(output))

	photo, trail := filepath.Join(out, "a.jpg"), filepath.Join(out, "trail.jpg")
	require.NoError(t, Run(t.Context(), Options{Inputs: []string{in}, Output: out}, fakeStyle{identity}))
	require.NoError(t, StarTrail(t.Context(), trailOptions(in, trail)))

	results, err := exif.Read([]string{photo, trail})
	require.NoError(t, err)
	assert.Equal(t, "X100", results[0].Info.Model)
	assert.Equal(t, "30", results[0].Info.ShutterSpeed)
	assert.Equal(t, "X100", results[1].Info.Model)
	assert.Empty(t, results[1].Info.ShutterSpeed)
}

func TestMissingExiftoolFailsBeforeSaving(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	writePhoto(t, filepath.Join(in, "a.jpg"), 8)
	t.Setenv("PATH", "")

	assert.ErrorContains(t, Run(t.Context(), Options{Inputs: []string{in}, Output: out}, fakeStyle{identity}), "brew install exiftool")
	assert.ErrorContains(t, StarTrail(t.Context(), trailOptions(in, filepath.Join(out, "trail.jpg"))), "brew install exiftool")
	entries, err := os.ReadDir(out)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
