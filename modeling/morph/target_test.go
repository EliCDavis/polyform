package morph

import (
	"testing"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestMirror(t *testing.T) {
	v := vector3.New[float64]
	base := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(-1, 0, 0), v(1, 0, 0), v(0, 1, 0)})
	target, err := Between("left", base, base.ModifyFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) vector3.Float64 {
		if i == 0 {
			return p.Add(v(-1, 1, 1))
		}
		return p
	}))
	require.NoError(t, err)
	mirrored, err := Mirror("right", target, v(0, 0, 0), v(1, 0, 0), .001)
	require.NoError(t, err)
	require.Equal(t, v(1, 1, 1), mirrored.Positions[1])
	require.Equal(t, v(0, 0, 0), mirrored.Positions[0])
	_, err = Mirror("bad", target, v(3, 0, 0), v(1, 0, 0), .001)
	require.Error(t, err)
}

func TestBetweenRejectsMalformedLayout(t *testing.T) {
	v := vector3.New[float64]
	base := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(0, 0, 0), v(1, 0, 0), v(0, 1, 0)})
	normals := []vector3.Float64{v(0, 0, 1), v(0, 0, 1), v(0, 0, 1)}
	_, err := Between("short", base.SetFloat3Attribute(modeling.NormalAttribute, normals), base.SetFloat3Attribute(modeling.NormalAttribute, normals[:1]))
	require.ErrorContains(t, err, "normal count")
	bad := base.SetIndices([]int{0, 1, 8})
	_, err = Between("bad", bad, bad)
	require.ErrorContains(t, err, "out of range")
}
