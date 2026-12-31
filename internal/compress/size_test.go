package compress

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSize(t *testing.T) {
	for _, test := range []struct {
		size                  Size
		width, height         int
		wantWidth, wantHeight int
	}{
		{Size{}, 400, 300, 400, 300},
		{Size{Scale: 0.5}, 401, 300, 201, 150},
		{Size{Scale: 2}, 400, 300, 800, 600},
		{Size{Width: 200}, 400, 300, 200, 150},
		{Size{Height: 150}, 400, 300, 200, 150},
		{Size{Width: 200, Height: 200}, 400, 300, 200, 150},
		{Size{Width: 200, Height: 200}, 300, 400, 150, 200},
		{Size{Width: 800}, 400, 300, 400, 300},
		{Size{Width: 800, Enlarge: true}, 400, 300, 800, 600},
		{Size{Width: 800, Height: 150}, 400, 300, 200, 150},
		{Size{Width: 10}, 4000, 20, 10, 1},
	} {
		width, height := test.size.Of(test.width, test.height)
		assert.Equal(t, [2]int{test.wantWidth, test.wantHeight}, [2]int{width, height}, "%+v", test)
	}
	assert.Error(t, Size{Scale: 1, Width: 5}.Check())
	assert.Error(t, Size{Width: -5}.Check())
	assert.Error(t, Size{Height: 70000}.Check())
	assert.NoError(t, Size{Width: 5, Height: 5}.Check())
}

func TestParseScale(t *testing.T) {
	for text, want := range map[string]float64{"50%": 0.5, "0.5": 0.5, "200%": 2, "2": 2, "12.5 %": 0} {
		got, err := ParseScale(text)
		if want == 0 {
			assert.Error(t, err, text)
			continue
		}
		require.NoError(t, err, text)
		assert.InDelta(t, want, got, 1e-9, text)
	}
	for _, text := range []string{"", "%", "0", "-50%", "50", "NaN", "Inf", "half"} { // 50 most likely means 50%
		_, err := ParseScale(text)
		assert.Error(t, err, text)
	}
}
