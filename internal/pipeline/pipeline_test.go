package pipeline

import (
	"bytes"
	"context"
	"errors"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sincerefly/capybara/internal/style"
)

type fakeStyle struct {
	render func(style.Photo) (image.Image, error)
}

func (fakeStyle) Spec() style.Spec                            { return style.Spec{Name: "fake"} }
func (fakeStyle) BindFlags(*pflag.FlagSet)                    {}
func (f fakeStyle) Render(p style.Photo) (image.Image, error) { return f.render(p) }
func identity(p style.Photo) (image.Image, error)             { return p.Image, nil }

func writePhoto(t *testing.T, path string, width int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, width, 1)), path))
}

func TestRunMirrorsInputTree(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	writePhoto(t, filepath.Join(in, "a.PNG"), 1)
	writePhoto(t, filepath.Join(in, "sub/deep/b.jpeg"), 1)
	require.NoError(t, os.WriteFile(filepath.Join(in, "notes.txt"), []byte("x"), 0o600))

	require.NoError(t, Run(t.Context(), Options{Inputs: []string{in}, Output: out, Workers: 4}, fakeStyle{identity}))
	assert.FileExists(t, filepath.Join(out, "a.PNG"))
	assert.FileExists(t, filepath.Join(out, "sub/deep/b.jpeg"))
	assert.NoFileExists(t, filepath.Join(out, "notes.txt"))
}

func TestRunContinuesAfterFailures(t *testing.T) {
	in, out := t.TempDir(), t.TempDir()
	writePhoto(t, filepath.Join(in, "a-bad.png"), 2)
	require.NoError(t, os.WriteFile(filepath.Join(in, "b-corrupt.jpg"), []byte("x"), 0o600))
	writePhoto(t, filepath.Join(in, "c-good.png"), 1)

	errBad := errors.New("bad photo")
	err := Run(t.Context(), Options{Inputs: []string{in}, Output: out, Workers: 1}, fakeStyle{func(p style.Photo) (image.Image, error) {
		if p.Image.Bounds().Dx() == 2 {
			return nil, errBad
		}
		return p.Image, nil
	}})
	require.ErrorIs(t, err, errBad)
	assert.ErrorContains(t, err, "a-bad.png")
	assert.ErrorContains(t, err, "b-corrupt.jpg")
	assert.FileExists(t, filepath.Join(out, "c-good.png"))
}

func TestRunStopsWhenCanceled(t *testing.T) {
	in := t.TempDir()
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png"} {
		writePhoto(t, filepath.Join(in, name), 1)
	}
	ctx, cancel := context.WithCancel(t.Context())
	rendered := 0
	err := Run(ctx, Options{Inputs: []string{in}, Output: t.TempDir(), Workers: 1}, fakeStyle{func(p style.Photo) (image.Image, error) {
		rendered++
		cancel()
		return p.Image, nil
	}})
	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, rendered, 4)
}

func TestRunInputErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	assert.Error(t, Run(t.Context(), Options{Inputs: []string{missing}, Output: t.TempDir()}, fakeStyle{identity}))
	assert.NoError(t, Run(t.Context(), Options{Inputs: []string{t.TempDir()}, Output: t.TempDir()}, fakeStyle{identity}), "empty folder")
}

func TestSkippedImagesAreReported(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	in := t.TempDir()
	writePhoto(t, filepath.Join(in, "a.png"), 1)
	for _, name := range []string{"notes.txt", ".hidden.heic"} {
		require.NoError(t, os.WriteFile(filepath.Join(in, name), nil, 0o600))
	}
	_, err := find(in, extensions...)
	require.NoError(t, err)
	assert.Empty(t, log.String(), "nothing worth a warning")

	for _, name := range []string{"b.HEIC", "c.heic", "d.CR3"} {
		require.NoError(t, os.WriteFile(filepath.Join(in, name), nil, 0o600))
	}
	paths, err := find(in, extensions...)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.png"}, paths)
	assert.Contains(t, log.String(), "level=WARN")
	assert.Contains(t, log.String(), `files="1 .cr3, 2 .heic"`)
	assert.Contains(t, log.String(), "capybara convert can read .heic")

	log.Reset()
	_, err = find(in, convertExtensions...)
	require.NoError(t, err)
	assert.Contains(t, log.String(), `files="1 .cr3"`)
	assert.NotContains(t, log.String(), "hint")
}
