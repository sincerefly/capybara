package assets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryFontLoads(t *testing.T) {
	for _, f := range []Font{
		AlibabaPuHuiTiLight, AlibabaPuHuiTiBold,
		RobotoLight, RobotoRegular, RobotoMedium, RobotoBold,
		Digital7, Digital7Mono,
	} {
		_, err := f.Face(12)
		assert.NoError(t, err, f)
	}
	_, err := Font("font/missing.ttf").Face(12)
	assert.Error(t, err)
}

func TestLogo(t *testing.T) {
	blank, err := Logo("")
	require.NoError(t, err)
	unknown, err := Logo("Canon")
	require.NoError(t, err)
	assert.Equal(t, blank, unknown)

	for _, maker := range []string{"SONY", "NIKON CORPORATION", "FUJIFILM", "Apple"} {
		logo, err := Logo(maker)
		require.NoError(t, err, maker)
		assert.NotEqual(t, blank, logo, maker)
	}
}
