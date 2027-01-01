package pipeline

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/style"
)

func TestExistingResultsAreSkipped(t *testing.T) {
	in := t.TempDir()
	names := []string{"old.jpg", "sub/new.jpg"}
	for _, name := range names {
		path := filepath.Join(in, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, encodeJPEG(t, quadrants(), 95), 0o600))
		exiftool(t, "-q", "-overwrite_original", "-Make=SONY", "-Model=X100", "-CreateDate=2024:05:01 08:10:06", path)
	}
	inputs := []string{in}
	melon := func() *style.Melon { return &style.Melon{BorderWidth: 10, BorderColor: color.White} }

	for name, test := range map[string]struct {
		folder, extension string
		run               func(out string, overwrite bool) error
	}{
		"style": {"", ".jpg", func(out string, overwrite bool) error {
			return Run(t.Context(), Options{Inputs: inputs, Output: out, Overwrite: overwrite}, fakeStyle{identity})
		}},
		"compress": {"", ".jpg", func(out string, overwrite bool) error {
			return Compress(t.Context(), CompressOptions{Inputs: inputs, Output: out, Lossless: true, Overwrite: overwrite})
		}},
		"rotate": {"", ".jpg", func(out string, overwrite bool) error {
			return Rotate(t.Context(), RotateOptions{Inputs: inputs, Output: out, Angle: 90, Overwrite: overwrite})
		}},
		"convert": {"", ".webp", func(out string, overwrite bool) error {
			opts := convertOptions(in, out, "webp")
			opts.Overwrite = overwrite
			return Convert(t.Context(), opts)
		}},
		"auto": {"", ".jpg", func(out string, overwrite bool) error {
			opts := convertOptions(in, out, "auto")
			opts.Overwrite = overwrite
			return Convert(t.Context(), opts)
		}},
		"preset": {"framed", ".png", func(out string, overwrite bool) error {
			return ApplyPresets(t.Context(), PresetOptions{Inputs: inputs, Output: out, Overwrite: overwrite, Presets: []Preset{{Name: "framed", Style: melon(), To: "png"}}})
		}},
	} {
		out := t.TempDir()
		result := func(name string) string {
			return filepath.Join(out, test.folder, strings.TrimSuffix(name, ".jpg")+test.extension)
		}
		old, added := result(names[0]), result(names[1])
		require.NoError(t, os.MkdirAll(filepath.Dir(old), 0o755))
		require.NoError(t, os.WriteFile(old, []byte("old"), 0o600))

		require.NoError(t, test.run(out, false), name)
		data, err := os.ReadFile(old)
		require.NoError(t, err)
		assert.Equal(t, "old", string(data), name)
		assert.FileExists(t, added, name)

		before, err := os.Stat(added)
		require.NoError(t, err)
		require.NoError(t, test.run(out, false), name)
		after, err := os.Stat(added)
		require.NoError(t, err)
		assert.True(t, os.SameFile(before, after), "%s: nothing left to do", name)

		require.NoError(t, test.run(out, true), name)
		data, err = os.ReadFile(old)
		require.NoError(t, err)
		assert.NotEqual(t, "old", string(data), name)

		// A failure keeps the old result, and leaves nothing unfinished behind.
		photo := filepath.Join(in, names[0])
		good, err := os.ReadFile(photo)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(photo, good[:200], 0o600))
		assert.Error(t, test.run(out, true), name)
		require.NoError(t, os.WriteFile(photo, good, 0o600))
		kept, err := os.ReadFile(old)
		require.NoError(t, err)
		assert.Equal(t, data, kept, name)
		leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(old), ".capybara-*"))
		require.NoError(t, err)
		assert.Empty(t, leftovers, name)
	}
}

func TestStarTrailKeepsExistingOutput(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "trail.png")
	writePhoto(t, filepath.Join(in, "a.png"), 4)
	require.NoError(t, os.WriteFile(out, []byte("old"), 0o600))
	opts := StarTrailOptions{Input: in, Output: out, Decay: 1, Sort: SortName}
	assert.ErrorContains(t, StarTrail(t.Context(), opts), "use --overwrite")
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "old", string(data))
}
