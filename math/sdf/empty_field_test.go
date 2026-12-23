package sdf_test

import (
	"testing"

	"github.com/EliCDavis/polyform/drawing/coloring"
	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fieldPort = nodes.Output[sample.Vec3ToFloat]

var (
	emptyField  = nodes.ConstOutput[sample.Vec3ToFloat]{}
	wiredSphere = nodes.ConstOutput[sample.Vec3ToFloat]{Val: sdf.Sphere(vector3.Zero[float64](), 1)}
)

func fieldFrom(node nodes.Node, port string) sample.Vec3ToFloat {
	return nodes.GetNodeOutputPort[sample.Vec3ToFloat](node, port).Value()
}

func TestCombinersSkipAnEmptyField(t *testing.T) {
	fields := []fieldPort{emptyField, wiredSphere, emptyField}
	tests := map[string]struct {
		node nodes.Node
		port string
	}{
		"union":               {&nodes.Struct[sdf.UnionNode]{Data: sdf.UnionNode{Fields: fields}}, "Union"},
		"smooth union":        {&nodes.Struct[sdf.SmoothUnionNode]{Data: sdf.SmoothUnionNode{Fields: fields}}, "Union"},
		"intersection":        {&nodes.Struct[sdf.IntersectionNode]{Data: sdf.IntersectionNode{Fields: fields}}, "Intersection"},
		"smooth intersection": {&nodes.Struct[sdf.SmoothIntersectionNode]{Data: sdf.SmoothIntersectionNode{Fields: fields}}, "Intersection"},
		"subtract nothing":    {&nodes.Struct[sdf.SubtractionNode]{Data: sdf.SubtractionNode{A: wiredSphere, B: emptyField}}, "Subtract"},
		"smooth subtract nothing": {
			&nodes.Struct[sdf.SmoothSubtractionNode]{Data: sdf.SmoothSubtractionNode{A: wiredSphere, B: emptyField}}, "Subtract",
		},
		"displace by nothing": {&nodes.Struct[sdf.DisplaceNode]{Data: sdf.DisplaceNode{Primitive: wiredSphere, Displacement: emptyField}}, "Field"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			field := fieldFrom(tc.node, tc.port)
			require.NotNil(t, field)
			assert.InDelta(t, -1, field(vector3.Zero[float64]()), 1e-9)
			assert.InDelta(t, 2, field(vector3.New(3., 0., 0.)), 1e-9)
		})
	}
}

func TestAnEmptyFieldStaysEmpty(t *testing.T) {
	mirror := &nodes.Struct[sdf.MirrorNode]{Data: sdf.MirrorNode{Field: emptyField}}
	tests := map[string]struct {
		node nodes.Node
		port string
	}{
		"union":               {&nodes.Struct[sdf.UnionNode]{Data: sdf.UnionNode{Fields: []fieldPort{emptyField}}}, "Union"},
		"smooth union":        {&nodes.Struct[sdf.SmoothUnionNode]{Data: sdf.SmoothUnionNode{Fields: []fieldPort{emptyField}}}, "Union"},
		"intersection":        {&nodes.Struct[sdf.IntersectionNode]{Data: sdf.IntersectionNode{Fields: []fieldPort{emptyField}}}, "Intersection"},
		"smooth intersection": {&nodes.Struct[sdf.SmoothIntersectionNode]{Data: sdf.SmoothIntersectionNode{Fields: []fieldPort{emptyField}}}, "Intersection"},
		"subtraction":         {&nodes.Struct[sdf.SubtractionNode]{Data: sdf.SubtractionNode{A: emptyField, B: wiredSphere}}, "Subtract"},
		"smooth subtraction":  {&nodes.Struct[sdf.SmoothSubtractionNode]{Data: sdf.SmoothSubtractionNode{A: emptyField, B: wiredSphere}}, "Subtract"},
		"translate":           {&nodes.Struct[sdf.TranslateNode]{Data: sdf.TranslateNode{Field: emptyField}}, "Result"},
		"rotate":              {&nodes.Struct[sdf.RotateNode]{Data: sdf.RotateNode{Field: emptyField}}, "Result"},
		"scale":               {&nodes.Struct[sdf.ScaleNode]{Data: sdf.ScaleNode{Field: emptyField}}, "Result"},
		"transform":           {&nodes.Struct[sdf.TransformNode]{Data: sdf.TransformNode{Field: emptyField}}, "Result"},
		"repeat": {
			&nodes.Struct[sdf.RepeatNode]{Data: sdf.RepeatNode{
				Field:      emptyField,
				Transforms: nodes.ConstOutput[[]trs.TRS]{Val: []trs.TRS{trs.Identity(), trs.Identity()}},
			}}, "Result",
		},
		"grow":     {&nodes.Struct[sdf.GrowNode]{Data: sdf.GrowNode{Field: emptyField, Distance: nodes.ConstOutput[float64]{Val: 1}}}, "Grow"},
		"shell":    {&nodes.Struct[sdf.ShellNode]{Data: sdf.ShellNode{Field: emptyField}}, "Shell"},
		"displace": {&nodes.Struct[sdf.DisplaceNode]{Data: sdf.DisplaceNode{Primitive: emptyField, Displacement: wiredSphere}}, "Field"},
		"falloff":  {&nodes.Struct[sdf.FalloffNode]{Data: sdf.FalloffNode{Field: emptyField, Width: nodes.ConstOutput[float64]{Val: 1}}}, "Out"},
		"mirror x": {mirror, "X"}, "mirror y": {mirror, "Y"}, "mirror z": {mirror, "Z"},
		"mirror xy": {mirror, "XY"}, "mirror xz": {mirror, "XZ"}, "mirror yz": {mirror, "YZ"}, "mirror xyz": {mirror, "XYZ"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			require.NotPanics(t, func() { assert.Nil(t, fieldFrom(tc.node, tc.port)) })
		})
	}
}

func TestSubtractionPassesBThroughWhenAIsUnwired(t *testing.T) {
	node := &nodes.Struct[sdf.SubtractionNode]{Data: sdf.SubtractionNode{B: wiredSphere}}
	assert.InDelta(t, -1, fieldFrom(node, "Subtract")(vector3.Zero[float64]()), 1e-9)
}

func TestColoredUnionsSkipAnEmptyField(t *testing.T) {
	red := coloring.Color{R: 1, A: 1}
	origin := vector3.Zero[float64]()
	fields := []nodes.Output[sdf.ColoredField]{
		nodes.ConstOutput[sdf.ColoredField]{},
		nodes.ConstOutput[sdf.ColoredField]{Val: sdf.ColoredField{Distance: wiredSphere.Val, Color: sdf.ConstantColor(red)}},
		nodes.ConstOutput[sdf.ColoredField]{},
	}
	for name, node := range map[string]nodes.Node{
		"hard":   &nodes.Struct[sdf.UnionColoredNode]{Data: sdf.UnionColoredNode{Fields: fields}},
		"smooth": &nodes.Struct[sdf.SmoothUnionColoredNode]{Data: sdf.SmoothUnionColoredNode{Fields: fields}},
	} {
		t.Run(name, func(t *testing.T) {
			got := nodes.GetNodeOutputPort[sdf.ColoredField](node, "Union").Value()
			require.NotNil(t, got.Distance)
			assert.InDelta(t, -1, got.Distance(origin), 1e-9)
			assert.Equal(t, red, got.Color(origin))
		})
	}
}

func TestColoringAnEmptyFieldStaysEmpty(t *testing.T) {
	node := &nodes.Struct[sdf.WithColorNode]{Data: sdf.WithColorNode{Field: emptyField}}
	assert.Nil(t, nodes.GetNodeOutputPort[sdf.ColoredField](node, "Out").Value().Distance)
}

func TestRaycastAgainstAnEmptyFieldMisses(t *testing.T) {
	node := &nodes.Struct[sdf.RaycastNode]{Data: sdf.RaycastNode{Field: emptyField}}
	require.NotPanics(t, func() {
		assert.False(t, nodes.GetNodeOutputPort[bool](node, "Hit").Value())
	})
}
