package colorizer

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	for input, want := range map[string]color.NRGBA{
		"red":                      {R: 255, A: 255},
		"AliceBlue":                {R: 240, G: 248, B: 255, A: 255},
		"#FF69B4":                  {R: 255, G: 105, B: 180, A: 255},
		"#ff69b480":                {R: 255, G: 105, B: 180, A: 128},
		"rgb(238,130,238)":         {R: 238, G: 130, B: 238, A: 255},
		"rgba(238, 130, 238, 230)": {R: 238, G: 130, B: 238, A: 230},
	} {
		got, err := Parse(input)
		require.NoError(t, err, input)
		assert.Equal(t, want, got, input)
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, input := range []string{
		"", "nocolor", "#", "#FFF", "#GG0000", "#FF69B4801",
		"rgb(1,2)", "rgb(256,0,0)", "rgb(-1,0,0)", "rgb(1,2,3", "rgba(1,2,3)", "rgba(1,2,3,x)",
	} {
		_, err := Parse(input)
		assert.Error(t, err, input)
	}
}
