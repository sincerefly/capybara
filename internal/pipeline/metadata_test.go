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
	photo, trail := filepath.Join(out, "a.jpg"), filepath.Join(out, "trail.jpg")
	run := func() {
		require.NoError(t, Run(t.Context(), Options{Input: in, Output: out}, fakeStyle{identity}))
		require.NoError(t, StarTrail(t.Context(), trailOptions(in, trail)))
	}

	if exif.Installed() {
		output, err := exec.Command("exiftool", "-overwrite_original", "-Model=X100", "-ExposureTime=30", source).CombinedOutput()
		require.NoError(t, err, string(output))
		run()
		results, err := exif.Read([]string{photo, trail})
		require.NoError(t, err)
		assert.Equal(t, "X100", results[0].Info.Model)
		assert.Equal(t, "30", results[0].Info.ShutterSpeed)
		assert.Equal(t, "X100", results[1].Info.Model)
		assert.Empty(t, results[1].Info.ShutterSpeed)
	}

	t.Setenv("PATH", "")
	require.NoError(t, os.RemoveAll(out))
	run()
	assert.FileExists(t, photo, "without exiftool")
	assert.FileExists(t, trail, "without exiftool")
}
