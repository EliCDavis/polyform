package rig

import (
	"testing"

	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestPaintWeights(t *testing.T) {
	s := editFixture(t)
	field := func(p vector3.Float64) float64 { return p.X()*.5 + p.Y() }
	a := Part{Chain: Joint{Name: "j.1"}, Field: field}
	b := Part{Chain: Joint{Name: "j.4"}, Field: field}
	painted, err := s.Paint([]Part{a}, 1)
	require.NoError(t, err)
	require.Equal(t, []Influence{{1, 1}}, painted.rows[0])
	require.Equal(t, []Influence{{1, .75}, {2, .25}}, painted.rows[1])
	require.Equal(t, s.rows[2], painted.rows[2])
	require.Equal(t, []Influence{{0, 1}}, s.rows[0])
	mixed, err := s.Paint([]Part{a, b}, 0)
	require.NoError(t, err)
	require.Equal(t, []Influence{{1, .5}, {4, .5}}, mixed.rows[0])
	require.Equal(t, s.rows[1:], mixed.rows[1:])
	_, err = s.Paint([]Part{{Chain: Joint{Name: "missing"}, Field: field}}, 0)
	require.Error(t, err)
	_, err = s.Paint([]Part{a}, -1)
	require.Error(t, err)
}
