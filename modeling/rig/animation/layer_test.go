package animation

import (
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	motion "github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestLayerClipMask(t *testing.T) {
	a := rig.Clip{Name: "rest", Duration: 2}
	b := rig.Clip{Name: "turn", Duration: 1}
	dst := rig.Clip{Name: "together", Duration: 2}
	neutral := quaternion.Identity()
	turn := quaternion.FromTheta(.7, vector3.Up[float64]())
	tracks := []rig.Track{{Clip: a, Rotations: []quaternion.Quaternion{neutral, neutral}}, {Clip: b, Rotations: []quaternion.Quaternion{neutral, turn}}}
	root := rig.Joint{Name: "base", Motion: tracks, Children: []rig.Joint{{Name: "hinge", Motion: tracks}}}
	composed, err := LayerClip(root, a, b, dst, motion.Layer{Start: .5}, []string{"hinge"}, 5)
	require.NoError(t, err)
	_, err = LayerClip(root, a, b, dst, motion.Layer{}, []string{"hinge", "hnige"}, 5)
	require.ErrorContains(t, err, "hnige")
	require.Len(t, root.Children[0].Motion, 2)
	r, ok := composed.Track(dst)
	require.True(t, ok)
	require.Equal(t, neutral, r[3])
	child, ok := composed.Children[0].Track(dst)
	require.True(t, ok)
	require.InDelta(t, 1., turn.Dot(child[3]), 1e-8)
	require.Equal(t, neutral, child[4])
	_, err = LayerClip(root, a, b, a, motion.Layer{}, nil, 5)
	require.Error(t, err)
}
