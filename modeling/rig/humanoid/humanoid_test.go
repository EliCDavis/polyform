package humanoid

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestTurnAccountsForJointRoll(t *testing.T) {
	x, y, z := vector3.Right[float64](), vector3.Up[float64](), vector3.Forward[float64]()
	q := quaternion.FromTheta(math.Pi/2, z)
	root := rig.Joint{Name: "extra", Children: []rig.Joint{{Name: "hinge", Rest: trs.Identity().SetRotation(q)}}}
	s, err := Bind(root, Map{LeftShin: "hinge"})
	require.NoError(t, err)
	rotations, err := s.Rotations(Turn{Role: LeftShin, Axis: x, Degrees: 90})
	require.NoError(t, err)
	require.InDelta(t, 0, q.Rotate(rotations["hinge"].Rotate(x)).Distance(z), 1e-10)
	local, err := s.Rotations(Turn{Role: LeftShin, Axis: x, Degrees: 90, Local: true})
	require.NoError(t, err)
	require.InDelta(t, 0, local["hinge"].Rotate(y).Distance(z), 1e-10)
	_, err = s.Rotations(Turn{Role: Head, Axis: z})
	require.Error(t, err)
	_, err = s.Rotations(Turn{Role: LeftShin})
	require.Error(t, err)
}

func TestBadMappings(t *testing.T) {
	root := rig.Joint{Name: "only"}
	for _, m := range []Map{{Chest: "absent"}, {Chest: "only", Neck: "only"}} {
		_, err := Bind(root, m)
		require.Error(t, err)
	}
}
