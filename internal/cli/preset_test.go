package cli

import (
	"image"
	"os"
	"testing"

	"github.com/kovidgoyal/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPresets(t *testing.T) {
	workspace(t)
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 60, 40)), "input/a.png"))
	require.NoError(t, os.WriteFile("config.toml", []byte(`
width = 7
color = "red"

[preset.Web]
style = "simple"
border-width = 10
width = 40
to = "png"

[preset.web-small]
extends = "web"
scale = "50%"

[preset.plain]
extends = "web"
style = "none"

[preset.output]
to = "png"
`), 0o600))
	t.Setenv("CAPYBARA_OUTPUT", "elsewhere")
	size := func(path string) image.Point {
		img, err := imaging.Open(path)
		require.NoError(t, err)
		return img.Bounds().Size()
	}

	out, err := run(t, "preset")
	require.NoError(t, err)
	assert.Contains(t, out, "share ")
	assert.Contains(t, out, "border-width=10 scale=50% style=simple to=png\n")
	assert.NoDirExists(t, "output")

	_, err = run(t, "preset", "web", "web-small", "plain", "output", "web")
	require.NoError(t, err)
	assert.Equal(t, image.Pt(40, 30), size("output/web/a.png"))
	assert.Equal(t, image.Pt(40, 30), size("output/web-small/a.png"), "half of 80x60, whatever the width it extends")
	assert.Equal(t, image.Pt(40, 27), size("output/plain/a.png"), "without border options either")
	assert.Equal(t, image.Pt(60, 40), size("output/output/a.png"))
	assert.NoDirExists(t, "elsewhere")

	_, err = run(t, "preset", "WEB", "--border-width", "20", "--width", "50", "-o", "flags")
	require.NoError(t, err)
	assert.Equal(t, image.Pt(50, 40), size("flags/web/a.png"))
	_, err = run(t, "preset", "archive", "--to", "png", "--style", "simple", "-o", "flags")
	require.NoError(t, err)
	assert.Equal(t, image.Pt(260, 240), size("flags/archive/a.png"))
}

func TestInvalidPresets(t *testing.T) {
	workspace(t)
	for config, message := range map[string]string{
		"":                                      `no preset "mine", there are archive, share`,
		"[preset.mine]\nwdith = 5":              `no option "wdith"`,
		"[preset.mine]\ncolor = \"red\"":        `no option "color" with style none`,
		"[preset.mine]\nstyle = \"nope\"":       "there are none, simple",
		"[preset.mine]\nwidth = \"wide\"":       "width",
		"[preset.mine]\nwidth = [1]":            "must be a text",
		"[preset.mine]\nto = \"gif\"":           "format must be",
		"[preset.mine]\nextends = \"nope\"":     "does not exist",
		"[preset.mine]\nwidth=5\nscale = \"2\"": "either a scale",
		"[preset.mine]\nextends = \"b\"\n[preset.b]\nextends = \"share\"": "only one level",
		"[preset]\nmine = 5":         "must be in a table",
		"[preset.\"../mine\"]":       "may only have letters",
		"[preset.\"a.b\"]\nwidth= 5": "may only have letters",
	} {
		require.NoError(t, os.WriteFile("config.toml", []byte(config), 0o600))
		_, err := run(t, "preset", "mine")
		assert.ErrorContains(t, err, message, config)
	}
	assert.NoDirExists(t, "output")
}
