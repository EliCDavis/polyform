package rig

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestSampleRotationConstantAngularSpeed(t *testing.T) {
	axis := vector3.Up[float64]()
	start := quaternion.Identity()
	end := quaternion.FromTheta(2*math.Pi/3, axis)
	want := quaternion.FromTheta(math.Pi/6, axis)
	for _, q := range []quaternion.Quaternion{end, quaternion.New(end.Dir().Scale(-1), -end.W())} {
		got := SampleRotation([]quaternion.Quaternion{start, q}, .25)
		require.InDelta(t, 1., got.Dot(want), 1e-9)
	}
}
