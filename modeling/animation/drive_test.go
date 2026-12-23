package animation

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDrivePreservesNarrowPeaksOnBothSlopes(t *testing.T) {
	input := Curve{NewFrame(0, -1.), NewFrame(1, 1.), NewFrame(2, 1.), NewFrame(3, -1.)}
	response := Curve{NewFrame(-1, 0.), NewFrame(.02, 0.), NewFrame(.021, 1.), NewFrame(.022, 0.), NewFrame(1, 0.)}
	driven, err := Drive(input, response)
	require.NoError(t, err)
	require.NoError(t, driven.Validate())
	require.Len(t, driven, 10)
	for _, time := range []float64{-.1, 0, .51025, .5105, .75, 1, 1.5, 2.4895, 2.48975, 4} {
		require.InDelta(t, response.At(input.At(time)), driven.At(time), 1e-10)
	}
	require.InDelta(t, 1., driven.At(.5105), 1e-10)
	_, err = Drive(input, Curve{NewFrame(0, math.NaN())})
	require.ErrorContains(t, err, "response")
	_, err = Drive(nil, response)
	require.ErrorContains(t, err, "input")
}
