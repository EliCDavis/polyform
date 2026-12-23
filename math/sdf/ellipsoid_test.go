package sdf_test

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ellipsoidDirections = []vector3.Float64{
	vector3.New(1., 0., 0.),
	vector3.New(0., 1., 0.),
	vector3.New(0., 0., 1.),
	vector3.New(1., 1., 0.).Normalized(),
	vector3.New(1., 0., 1.).Normalized(),
	vector3.New(0., 1., 1.).Normalized(),
	vector3.New(1., 1., 1.).Normalized(),
	vector3.New(-0.3, 0.8, 0.5).Normalized(),
}

func TestEllipsoidSurfaceSitsAtRadii(t *testing.T) {
	radii := vector3.New(1., 0.5, 0.25)
	field, err := sdf.Ellipsoid(vector3.Zero[float64](), radii)
	require.NoError(t, err)

	for _, dir := range ellipsoidDirections {
		want := 1 / dir.DivByVector(radii).Length()
		assert.InDelta(t, want, surfaceAlong(field, dir), 1e-9)
	}
}

func TestEllipsoidFollowsPosition(t *testing.T) {
	center := vector3.New(2., -1., 0.5)
	field, err := sdf.Ellipsoid(center, vector3.New(1., 0.5, 0.25))
	require.NoError(t, err)

	assert.InDelta(t, 0, field(center.Add(vector3.New(1., 0., 0.))), 1e-9)
	assert.InDelta(t, 0, field(center.Add(vector3.New(0., -0.5, 0.))), 1e-9)
	assert.InDelta(t, 0, field(center.Add(vector3.New(0., 0., 0.25))), 1e-9)
}

func TestEllipsoidDistanceNearSurface(t *testing.T) {
	radii := vector3.New(1., 0.5, 0.25)
	field, err := sdf.Ellipsoid(vector3.Zero[float64](), radii)
	require.NoError(t, err)

	for _, dir := range ellipsoidDirections {
		onSurface := dir.Scale(1 / dir.DivByVector(radii).Length())
		normal := onSurface.DivByVector(radii).DivByVector(radii).Normalized()

		for _, offset := range []float64{0.05, 0.02, -0.02} {
			got := field(onSurface.Add(normal.Scale(offset)))
			assert.InDelta(t, offset, got, math.Abs(offset)*0.15, "direction %v offset %g", dir, offset)
		}
	}
}

func TestEllipsoidDepthNeverExceedsSmallestRadius(t *testing.T) {
	field, err := sdf.Ellipsoid(vector3.Zero[float64](), vector3.New(1., 0.5, 0.25))
	require.NoError(t, err)

	assert.Equal(t, -0.25, field(vector3.Zero[float64]()))
	for x := -0.9; x <= 0.9; x += 0.1 {
		got := field(vector3.New(x, 0., 0.))
		assert.False(t, math.IsNaN(got))
		assert.GreaterOrEqual(t, got, -0.25)
		assert.Less(t, got, 0.)
	}
}

func TestEllipsoidWithEqualRadiiIsASphere(t *testing.T) {
	center := vector3.New(0.2, 0.1, -0.4)
	field, err := sdf.Ellipsoid(center, vector3.Fill(0.7))
	require.NoError(t, err)
	sphere := sdf.Sphere(center, 0.7)

	for _, p := range []vector3.Float64{
		center, vector3.New(2., 0., 0.), vector3.New(0.3, 0.3, -0.2), vector3.New(-1., 4., 2.),
	} {
		assert.InDelta(t, sphere(p), field(p), 1e-9)
	}
}

func TestEllipsoidNegativeRadiiMatchPositive(t *testing.T) {
	positive, err := sdf.Ellipsoid(vector3.Zero[float64](), vector3.New(1., 0.5, 0.25))
	require.NoError(t, err)
	negative, err := sdf.Ellipsoid(vector3.Zero[float64](), vector3.New(-1., 0.5, -0.25))
	require.NoError(t, err)

	for _, p := range []vector3.Float64{
		vector3.Zero[float64](), vector3.New(0.4, 0.1, 0.05), vector3.New(2., 1., -3.),
	} {
		assert.Equal(t, positive(p), negative(p))
	}
}

func TestEllipsoidRejectsAZeroRadius(t *testing.T) {
	_, err := sdf.Ellipsoid(vector3.Zero[float64](), vector3.New(1., 0., 0.25))
	assert.Error(t, err)
}
