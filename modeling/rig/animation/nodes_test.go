package animation_test

import (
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

func TestClipNodeSpreadsPhaseFromZeroToOne(t *testing.T) {
	node := nodetest.NewNode(animation.ClipNode{
		Name:     nodetest.NewPortValue("wag"),
		Duration: nodetest.NewPortValue(0.5),
		Samples:  nodetest.NewPortValue(5),
	})
	assert.Equal(t, rig.Clip{Name: "wag", Duration: 0.5}, nodes.GetNodeOutputPort[rig.Clip](node, "Clip").Value())
	assert.Equal(t, []float64{0, 0.25, 0.5, 0.75, 1}, nodes.GetNodeOutputPort[[]float64](node, "Phase").Value())
}

func TestPoseMeshNodeLeavesTheMeshAtRestWithoutAClip(t *testing.T) {
	limb, err := rig.Chain("limb", geometry.FrameTRSs(geometry.PathFrames([]vector3.Float64{vector3.New(0., 0., 0.), vector3.New(0., 0., 1.)}, false)))
	require.NoError(t, err)
	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.New(0., 0., 0.5)},
	}, nil, nil)
	mesh = rig.Skin{{{Joint: 0, Weight: 1}}}.Write(mesh, 4)

	node := nodetest.NewNode(animation.PoseMeshNode{
		Mesh:     nodetest.NewPortValue(mesh),
		Skeleton: nodetest.NewPortValue(limb),
	})
	out := nodes.GetNodeOutputPort[modeling.Mesh](node, "Out").Value()
	assert.Equal(t, vector3.New(0., 0., 0.5), out.Float3Attribute(modeling.PositionAttribute).At(0))
}
