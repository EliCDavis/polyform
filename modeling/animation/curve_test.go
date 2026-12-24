package animation

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestTimedLayers(t *testing.T) {
	_, err := Keyframes([]float64{0, 0}, []float64{1, 2})
	require.Error(t, err)
	c, err := Keyframes([]float64{0, .25, 1}, []float64{0, 1, 0})
	require.NoError(t, err)
	require.Equal(t, .5, Curve(c).At(.625))
	require.Zero(t, Curve(c).At(-1))
	_, err = Curve(c).AngleAxis(vector3.Zero[float64](), 0, 1)
	require.Error(t, err)
	axis := vector3.Up[float64]()
	keys, err := Curve(c).AngleAxis(axis, 0, math.Pi/2)
	require.NoError(t, err)
	ref := quaternion.FromTheta(.2, axis)
	layer := Layer{Start: .25, Repeat: true, Additive: true, Influence: Curve{NewFrame(0, .5)}}
	out, err := layer.RotationFrames(UniformFrames([]quaternion.Quaternion{ref, ref}, 2), keys, 2, 9)
	require.NoError(t, err)
	for _, i := range []int{2, 6} {
		require.InDelta(t, 1., out[i].Val().Dot(quaternion.FromTheta(.2+math.Pi/4, axis)), 1e-8)
	}
	require.InDelta(t, 1., out[0].Val().Dot(ref), 1e-8)
}

func TestComposePreservesNarrowPeaksOnBothSlopes(t *testing.T) {
	inner := Curve{NewFrame(0, -1.), NewFrame(1, 1.), NewFrame(2, 1.), NewFrame(3, -1.)}
	outer := Curve{NewFrame(-1, 0.), NewFrame(.02, 0.), NewFrame(.021, 1.), NewFrame(.022, 0.), NewFrame(1, 0.)}
	composed, err := outer.Compose(inner)
	require.NoError(t, err)
	require.NoError(t, composed.Validate())
	require.Len(t, composed, 10)
	for _, time := range []float64{-.1, 0, .51025, .5105, .75, 1, 1.5, 2.4895, 2.48975, 4} {
		require.InDelta(t, outer.At(inner.At(time)), composed.At(time), 1e-10)
	}
	require.InDelta(t, 1., composed.At(.5105), 1e-10)
	_, err = Curve{NewFrame(0, math.NaN())}.Compose(inner)
	require.ErrorContains(t, err, "outer")
	_, err = outer.Compose(nil)
	require.ErrorContains(t, err, "inner")
}
