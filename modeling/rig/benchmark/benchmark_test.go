package benchmark

import (
	"testing"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func square() modeling.Mesh {
	return modeling.NewTriangleMesh([]int{0, 1, 2, 1, 3, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{
		vector3.Zero[float64](), vector3.Right[float64](), vector3.Up[float64](), vector3.New(1., 1., 0.),
	})
}
func TestMeasure(t *testing.T) {
	m := square()
	s := Suite{Poses: []Pose{{Name: "stretch"}}, Regions: []Region{{"bottom", func(p vector3.Float64) bool { return p.Y() == 0 }}}}
	got, err := s.Run(m, func(Pose) (modeling.Mesh, error) {
		return m.ModifyFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) vector3.Float64 {
			if i == 0 {
				return p.Sub(vector3.Right[float64]())
			}
			return p
		}), nil
	})
	require.NoError(t, err)
	all := got[0].Regions["all"]
	require.Equal(t, 5, all.Edges)
	require.Equal(t, [2]int{0, 1}, all.WorstEdge)
	require.InDelta(t, .8+.2*(1.4142135623730951-1), all.P95, 1e-10)
	require.Equal(t, 1, got[0].Regions["bottom"].Edges)
	require.Equal(t, 1., got[0].Regions["bottom"].P95)
}

func TestInvalidInputs(t *testing.T) {
	m := square()
	s := Suite{Poses: []Pose{{Name: "bad"}}}
	_, err := s.Run(m, func(Pose) (modeling.Mesh, error) { return m.SetIndices([]int{0, 2, 1, 1, 3, 2}), nil })
	require.Error(t, err)
	s.Regions = []Region{{"empty", func(vector3.Float64) bool { return false }}}
	_, err = s.Run(m, func(Pose) (modeling.Mesh, error) { return m, nil })
	require.Error(t, err)
}
