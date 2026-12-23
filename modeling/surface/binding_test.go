package surface_test

import (
	"testing"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/morph"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestBinding(t *testing.T) {
	v := vector3.New[float64]
	base := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(0, 0, 0), v(1, 0, 0), v(0, 1, 0)})
	points := []vector3.Float64{v(.25, .5, .125)}
	b, err := surface.Bind(base, points, .25)
	require.NoError(t, err)
	require.Equal(t, [3]float64{.25, .25, .5}, b.Sample(0).Weights)
	rest, err := b.Evaluate(base)
	require.NoError(t, err)
	require.Equal(t, points, rest)
	rotated := base.SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(0, 0, 0), v(1, 0, 0), v(0, 0, 1)})
	want := v(.25, -.125, .5)
	moved, err := b.Evaluate(rotated)
	require.NoError(t, err)
	require.Equal(t, want, moved[0])
	_, err = surface.Bind(base, points, .05)
	require.Error(t, err)
	_, err = b.Evaluate(base.SetIndices([]int{0, 2, 1}))
	require.Error(t, err)
	_, err = b.Evaluate(base.Scale(v(1, 0, 1)))
	require.Error(t, err)

	attachment := modeling.NewMesh(modeling.PointTopology, []int{0}).SetFloat3Attribute(modeling.PositionAttribute, points)
	src := rig.WriteSkin(base, [][]rig.Influence{{{Joint: 1, Weight: 1}}, {{Joint: 2, Weight: 1}}, {{Joint: 1, Weight: .5}, {Joint: 2, Weight: .5}}}, 4)
	dst, err := rig.TransferWeights(src, attachment, b)
	require.NoError(t, err)
	skin, err := rig.ReadSkin(dst)
	require.NoError(t, err)
	require.Equal(t, []rig.Influence{{Joint: 1, Weight: .5}, {Joint: 2, Weight: .5}}, skin[0])

	target, err := morph.Between("bend", base, rotated)
	require.NoError(t, err)
	transferred, err := morph.Transfer(target, b, attachment)
	require.NoError(t, err)
	shape, err := morph.Apply(attachment, []morph.Target{transferred}, []float64{1})
	require.NoError(t, err)
	require.Equal(t, want, shape.Float3Attribute(modeling.PositionAttribute).At(0))
	half := target.Mask(func(vector3.Float64) float64 { return .5 })
	shape, err = morph.Apply(base, []morph.Target{half, target}, []float64{1, .25})
	require.NoError(t, err)
	require.Equal(t, v(0, .25, .75), shape.Float3Attribute(modeling.PositionAttribute).At(2))
	_, err = morph.Between("wrong", base, base.SetIndices([]int{2, 0, 1}))
	require.Error(t, err)
}
