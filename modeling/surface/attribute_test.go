package surface_test

import (
	"testing"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
	"github.com/stretchr/testify/require"
)

func TestSampleAttributes(t *testing.T) {
	v2, v3, v4 := vector2.New[float64], vector3.New[float64], vector4.New[float64]
	src := modeling.NewTriangleMesh([]int{0, 1, 2}).
		SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v3(0, 0, 0), v3(1, 0, 0), v3(0, 1, 0)}).
		SetFloat1Attribute("factor", []float64{0, 2, 4}).
		SetFloat2Attribute("uv", []vector2.Float64{v2(0, 0), v2(1, 0), v2(0, 1)}).
		SetFloat4Attribute("rgba", []vector4.Float64{v4(1, 0, 0, 1), v4(0, 1, 0, 1), v4(0, 0, 1, 1)})
	dst := modeling.NewMesh(modeling.PointTopology, []int{0}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v3(.25, .5, 1)})
	b, err := surface.BindMesh(src, dst, 0)
	require.NoError(t, err)
	scalar, err := surface.SampleAttribute1D(b, src, "factor")
	require.NoError(t, err)
	require.Equal(t, 2.5, scalar[0])
	uv, err := surface.SampleAttribute2D(b, src, "uv")
	require.NoError(t, err)
	require.Equal(t, v2(.25, .5), uv[0])
	position, err := surface.SampleAttribute3D(b, src, modeling.PositionAttribute)
	require.NoError(t, err)
	require.Equal(t, v3(.25, .5, 0), position[0])
	rgba, err := surface.SampleAttribute4D(b, src, "rgba")
	require.NoError(t, err)
	require.Equal(t, v4(.25, .25, .5, 1), rgba[0])
	_, err = surface.SampleAttribute2D(b, src, "factor")
	require.ErrorContains(t, err, "factor")
}
