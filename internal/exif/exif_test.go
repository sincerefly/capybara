package exif

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/barasher/go-exiftool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseNikon(t *testing.T) {
	fields := map[string]any{
		"Make": "NIKON CORPORATION", "Model": "NIKON Z 30",
		"FocalLength": "50.0 mm", "ScaleFactor35efl": 1.5,
	}
	info := parse(exiftool.FileMetadata{Fields: fields})
	assert.Equal(t, "NIKON", info.Make)
	assert.Equal(t, "75 mm", info.FocalLength35, "derived from the scale factor")

	fields["FocalLengthIn35mmFormat"] = "70 mm"
	assert.Equal(t, "70 mm", parse(exiftool.FileMetadata{Fields: fields}).FocalLength35, "recorded value wins")

	delete(fields, "FocalLengthIn35mmFormat")
	fields["FocalLength"] = "unknown"
	assert.Empty(t, parse(exiftool.FileMetadata{Fields: fields}).FocalLength35)
}

func TestExposure(t *testing.T) {
	info := parse(exiftool.FileMetadata{Fields: map[string]any{
		"Make": "SONY", "FocalLengthIn35mmFormat": "70 mm", "Aperture": 4.5, "ShutterSpeed": "1/800", "ISO": 250.0,
	}})
	assert.Equal(t, "70mm f/4.5 1/800s ISO250", info.Exposure())
}

func TestTaken(t *testing.T) {
	taken, err := Info{CreateDate: "2024:07:29 21:22:01"}.Taken()
	require.NoError(t, err)
	assert.Equal(t, "2024-07-29 21:22:01", taken.Format("2006-01-02 15:04:05"))

	for _, date := range []string{"", "0000:00:00 00:00:00"} {
		_, err := Info{CreateDate: date}.Taken()
		assert.Error(t, err, date)
	}
}

func TestRead(t *testing.T) {
	results, err := Read([]string{"missing.jpg", "../../input/nikon-z30.jpg"})
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Error(t, results[0].Err)
	require.NoError(t, results[1].Err)
	assert.Equal(t, "NIKON", results[1].Info.Make)
	assert.Equal(t, "NIKON Z 30", results[1].Info.Model)
	assert.NotEmpty(t, results[1].Info.FocalLength35)
}

func TestReadMatchesFullExtraction(t *testing.T) {
	paths, err := filepath.Glob("../../input/*.jpg")
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	results, err := Read(paths)
	require.NoError(t, err)

	et, err := exiftool.NewExiftool()
	require.NoError(t, err)
	for i, meta := range et.ExtractMetadata(paths...) {
		require.NoError(t, meta.Err)
		assert.Equal(t, parse(meta), results[i].Info, paths[i])
	}
	_ = et.Close() // see Read
}

// exiftool may stop reading as soon as it is told to quit, before go-exiftool
// has written its last line.
func TestReadIgnoresFailureToClose(t *testing.T) {
	const script = `#!/bin/sh
while read -r line && [ "$line" != -execute ]; do :; done
exec <&-
echo '[{"Model":"X100"}]'
echo '{ready}'
`
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "exiftool"), []byte(script), 0o700))
	t.Setenv("PATH", bin)

	results, err := Read([]string{"../../input/iphone11.jpg"})
	require.NoError(t, err)
	require.NoError(t, results[0].Err)
	assert.Equal(t, "X100", results[0].Info.Model)
}
