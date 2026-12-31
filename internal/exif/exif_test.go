package exif

import (
	"os/exec"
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
	if _, err := exec.LookPath("exiftool"); err != nil {
		t.Skip("exiftool is not installed")
	}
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
	if _, err := exec.LookPath("exiftool"); err != nil {
		t.Skip("exiftool is not installed")
	}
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
	require.NoError(t, et.Close())
}
