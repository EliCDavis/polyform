package marching_test

import (
	"testing"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/marching"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/nodes/logic"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func switchedOff(t *testing.T, field sample.Vec3ToFloat) nodes.Output[sample.Vec3ToFloat] {
	t.Helper()
	gate := &nodes.Struct[logic.SelectNode]{}
	require.NoError(t, gate.Inputs()["A"].(nodes.SingleValueInputPort).Set(nodes.ConstOutput[sample.Vec3ToFloat]{Val: field}))
	return nodes.GetNodeOutputPort[sample.Vec3ToFloat](gate, "Out")
}

func march(field nodes.Output[sample.Vec3ToFloat]) modeling.Mesh {
	node := &nodes.Struct[marching.MarchNode]{Data: marching.MarchNode{
		Field:      field,
		Resolution: nodes.ConstOutput[float64]{Val: 8},
		Domain:     nodes.ConstOutput[geometry.AABB]{Val: geometry.NewAABB(vector3.Zero[float64](), vector3.Fill(3.))},
	}}
	return nodes.GetNodeOutputPort[modeling.Mesh](node, "Mesh").Value()
}

func TestMarchingAUnionWithASwitchedOffPart(t *testing.T) {
	body := nodes.ConstOutput[sample.Vec3ToFloat]{Val: sdf.Sphere(vector3.Zero[float64](), 1)}
	moved := &nodes.Struct[sdf.TranslateNode]{Data: sdf.TranslateNode{
		Field:    switchedOff(t, body.Val),
		Position: nodes.ConstOutput[vector3.Float64]{Val: vector3.New(1., 0., 0.)},
	}}
	union := &nodes.Struct[sdf.SmoothUnionNode]{Data: sdf.SmoothUnionNode{Fields: []nodes.Output[sample.Vec3ToFloat]{
		body,
		nodes.GetNodeOutputPort[sample.Vec3ToFloat](moved, "Result"),
	}}}

	want := march(body)
	require.Positive(t, want.PrimitiveCount())
	assert.Equal(t, want.PrimitiveCount(), march(nodes.GetNodeOutputPort[sample.Vec3ToFloat](union, "Union")).PrimitiveCount())
}

func TestMarchingASwitchedOffFieldIsEmpty(t *testing.T) {
	assert.Zero(t, march(switchedOff(t, sdf.Sphere(vector3.Zero[float64](), 1))).PrimitiveCount())
}
