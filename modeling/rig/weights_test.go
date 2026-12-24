package rig

import (
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func editFixture(t *testing.T) SkinWeights {
	t.Helper()
	frames := make([]trs.TRS, 6)
	for i := range frames {
		frames[i] = trs.New(vector3.New(float64(i), 0., 0.), trs.Identity().Rotation(), vector3.New(1., 1., 1.))
	}
	root, err := Chain("j", frames)
	require.NoError(t, err)
	p := []vector3.Float64{vector3.New(0., 0., 0.), vector3.New(1., 0., 0.), vector3.New(0., 1., 0.)}
	m := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, p)
	m = Skin{{{0, 1}}, {{1, .5}, {2, .5}}, {{3, .4}, {4, .4}, {5, .2}}}.Write(m, 4)
	s, err := EditSkin(m, root)
	require.NoError(t, err)
	return s
}

func TestPaintWeights(t *testing.T) {
	s := editFixture(t)
	field := func(p vector3.Float64) float64 { return p.X()*.5 + p.Y() }
	a := Part{Chain: Joint{Name: "j.1"}, Field: field}
	b := Part{Chain: Joint{Name: "j.4"}, Field: field}
	painted, err := s.Paint([]Part{a}, 1)
	require.NoError(t, err)
	require.Equal(t, Influences{{1, 1}}, painted.rows[0])
	require.Equal(t, Influences{{1, .75}, {2, .25}}, painted.rows[1])
	require.Equal(t, s.rows[2], painted.rows[2])
	require.Equal(t, Influences{{0, 1}}, s.rows[0])
	mixed, err := s.Paint([]Part{a, b}, 0)
	require.NoError(t, err)
	require.Equal(t, Influences{{1, .5}, {4, .5}}, mixed.rows[0])
	require.Equal(t, s.rows[1:], mixed.rows[1:])
	_, err = s.Paint([]Part{{Chain: Joint{Name: "missing"}, Field: field}}, 0)
	require.Error(t, err)
	_, err = s.Paint([]Part{a}, -1)
	require.Error(t, err)
}

func TestMaskedDiffuseAndGroupPruning(t *testing.T) {
	s := editFixture(t)
	r := WeightRegion{Amount: .5, Iterations: 1, Pins: func(p vector3.Float64) float64 { return .5 - p.X() }, Mask: func(p vector3.Float64) float64 { return p.Y() }}
	a, err := s.Diffuse(r)
	require.NoError(t, err)
	require.Len(t, a.rows[0], 6)
	require.Len(t, s.rows[0], 1)
	require.Equal(t, s.rows[1:], a.rows[1:])
	require.Equal(t, .5, a.rows[0][0].Weight)
	small := Joint{Name: "j.5"}
	m, err := a.Prune([]Joint{small}, 4)
	require.NoError(t, err)
	got, err := ReadSkin(m)
	require.NoError(t, err)
	require.NoError(t, got.Validate(6))
	require.Len(t, got[0], 4)
	require.Equal(t, 5, got[0][3].Joint)
	require.InDelta(t, .05, got[0][3].Weight, 1e-10)
	_, err = a.Prune([]Joint{small, small}, 4)
	require.Error(t, err)
	_, err = a.Prune([]Joint{small}, 1)
	require.Error(t, err)
	_, err = a.Prune([]Joint{{Name: "missing"}}, 4)
	require.Error(t, err)
	_, err = a.Preview(m, Clip{}, 0, .01)
	require.NoError(t, err)
}

func TestDiffuseChainBoundaryAndRatios(t *testing.T) {
	s := editFixture(t)
	chain := Joint{Name: "j.1", Children: []Joint{{Name: "j.2"}}}
	r := WeightRegion{Amount: 1, Iterations: 1}
	a, err := s.DiffuseChain(chain, "j.0", r, nil)
	require.NoError(t, err)
	require.Equal(t, Influences{{0, .5}, {1, .5}}, a.rows[0])
	require.Equal(t, Influences{{0, 1}}, a.rows[1])
	r.Amount = .5
	a, err = s.DiffuseChain(chain, "j.0", r, nil)
	require.NoError(t, err)
	require.Equal(t, Influences{{1, .25}, {2, .25}, {0, .5}}, a.rows[1])
	b, err := s.DiffuseChain(chain, "j.0", r, func(p vector3.Float64) float64 { return .5 - p.X() })
	require.NoError(t, err)
	require.Equal(t, Influences{{0, 1}}, b.rows[1])
	require.Equal(t, s.rows[0], b.rows[0])
	_, err = s.DiffuseChain(chain, "j.2", r, nil)
	require.Error(t, err)
	r.Amount = -1
	_, err = s.Diffuse(r)
	require.Error(t, err)
}

func TestPruningHeatMeasuresPosedDistance(t *testing.T) {
	s := editFixture(t)
	clip := Clip{Name: "bend", Duration: 1}
	s.root.Children[0].Motion = []Track{{Clip: clip, Rotations: animation.UniformFrames([]quaternion.Quaternion{quaternion.FromTheta(1.5, vector3.Up[float64]())}, 1)}}
	s.rows[0] = Influences{{0, .6}, {1, .4}}
	m, err := s.Prune(nil, 1)
	require.NoError(t, err)
	hot, err := s.Preview(m, clip, 0, .1)
	require.NoError(t, err)
	require.Equal(t, vector3.New(1., 0., 0.), hot.Float3Attribute(modeling.ColorAttribute).At(0))
	cold, err := s.Preview(m, Clip{}, 0, .1)
	require.NoError(t, err)
	require.InDelta(t, 0, cold.Float3Attribute(modeling.ColorAttribute).At(0).X(), 1e-8)
	_, err = EditSkin(m.SetIndices([]int{0, 1, 90}), s.root)
	require.Error(t, err)
}

func TestDiffuseMovesCoincidentVerticesTogether(t *testing.T) {
	root := editFixture(t).root
	v := vector3.New[float64]
	m := modeling.NewTriangleMesh([]int{0, 1, 2, 3, 5, 4}).SetFloat3Attribute(modeling.PositionAttribute,
		[]vector3.Float64{v(-1, 0, 0), v(0, 0, 0), v(0, 1, 0), v(1, 0, 0), v(0, 0, 0), v(0, 1, 0)})
	m = Skin{{{0, 1}}, {{0, 1}}, {{0, 1}}, {{1, 1}}, {{0, 1}}, {{0, 1}}}.Write(m, 4)
	s, err := EditSkin(m, root)
	require.NoError(t, err)
	r := WeightRegion{Amount: .5, Iterations: 3}

	all, err := s.Diffuse(r)
	require.NoError(t, err)
	require.Len(t, all.rows[1], 2)
	require.Equal(t, all.rows[1], all.rows[4])
	require.Equal(t, all.rows[2], all.rows[5])

	chain, err := s.DiffuseChain(Joint{Name: "j.1"}, "j.0", r, nil)
	require.NoError(t, err)
	require.Len(t, chain.rows[1], 2)
	require.Equal(t, chain.rows[1], chain.rows[4])
}
