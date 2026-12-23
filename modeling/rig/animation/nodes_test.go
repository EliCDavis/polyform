package animation_test

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/modeling/rig/animation"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/nodes/nodetest"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chain(t *testing.T, name string, points ...vector3.Float64) rig.Joint {
	t.Helper()
	joint, err := rig.Chain(name, geometry.FrameTRSs(geometry.PathFrames(points, false)))
	require.NoError(t, err)
	return joint
}

func angleOf(t *testing.T, joint rig.Joint, clip rig.Clip, key int) float64 {
	t.Helper()
	rotations, ok := joint.Track(clip)
	require.True(t, ok, joint.Name)
	return 2 * math.Acos(rotations[key].W())
}

func TestClipNodeSpreadsPhaseFromZeroToOne(t *testing.T) {
	node := nodetest.NewNode(animation.ClipNode{
		Name:     nodetest.NewPortValue("wag"),
		Duration: nodetest.NewPortValue(0.5),
		Samples:  nodetest.NewPortValue(5),
	})
	assert.Equal(t, rig.Clip{Name: "wag", Duration: 0.5}, nodes.GetNodeOutputPort[rig.Clip](node, "Clip").Value())
	assert.Equal(t, []float64{0, 0.25, 0.5, 0.75, 1}, nodes.GetNodeOutputPort[[]float64](node, "Phase").Value())
}

func TestAnimateChainSpreadsTheBendOverItsBones(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))

	animated, err := animation.AnimateChain(limb, clip, []float64{0, 1}, vector3.Up[float64](), 0)
	require.NoError(t, err)

	joints, _ := animated.Flatten()
	assert.InDelta(t, 0.5, angleOf(t, joints[0], clip, 1), 1e-9)
	assert.InDelta(t, 0.5, angleOf(t, joints[1], clip, 1), 1e-9)
	_, moves := joints[2].Track(clip)
	assert.False(t, moves, "the end joint has no bone to turn")
	assert.Empty(t, limb.Motion, "the chain passed in is left as it was")
}

func TestAnimateChainFalloffMovesTheBendTowardTheTip(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))

	animated, err := animation.AnimateChain(limb, clip, []float64{1}, vector3.Up[float64](), 1)
	require.NoError(t, err)

	joints, _ := animated.Flatten()
	_, moves := joints[0].Track(clip)
	assert.False(t, moves, "a joint with no share of the bend gets no track")
	assert.InDelta(t, 1, angleOf(t, joints[1], clip, 0), 1e-9)
}

func TestAnimateChainRefusesAClipTheChainAlreadyHas(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.))

	once, err := animation.AnimateChain(limb, clip, []float64{1}, vector3.Up[float64](), 0)
	require.NoError(t, err)
	_, err = animation.AnimateChain(once, clip, []float64{1}, vector3.Up[float64](), 0)
	assert.ErrorContains(t, err, "limb.0")

	other, err := animation.AnimateChain(once, rig.Clip{Name: "idle", Duration: 3}, []float64{1}, vector3.Up[float64](), 0)
	require.NoError(t, err)
	assert.Len(t, other.Clips(), 2)
}

func TestPoseMeshNodeLeavesTheMeshAtRestWithoutAClip(t *testing.T) {
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.))
	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.New(0., 0., 0.5)},
	}, nil, nil)
	mesh = rig.WriteSkin(mesh, [][]rig.Influence{{{Joint: 0, Weight: 1}}}, 4)

	node := nodetest.NewNode(animation.PoseMeshNode{
		Mesh:     nodetest.NewPortValue(mesh),
		Skeleton: nodetest.NewPortValue(limb),
	})
	out := nodes.GetNodeOutputPort[modeling.Mesh](node, "Out").Value()
	assert.Equal(t, vector3.New(0., 0., 0.5), out.Float3Attribute(modeling.PositionAttribute).At(0))
}
