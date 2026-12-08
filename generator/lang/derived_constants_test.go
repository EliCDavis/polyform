package lang_test

import (
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGraphsReadConstantsBuiltFromConstants(t *testing.T) {
	src := `
padH := 0.07
sink := 0.03
padY := (padH - sink) / 2.0
half := padY * 0.5
graph Pad() (Out float64) {
	Out = half + padY
}
p := Pad()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: p))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.InDelta(t, 0.03, evaluate(t, instance, "p", "Out"), 1e-12)

	msgs := compileErrors(t, `
s := sequence.Linear(Start: 0.0, End: 1.0, Samples: 2)
w := s * 2.0
graph G() (Out []float64) {
	Out = w
}
g := G()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: g)))]))
`)
	require.NotEmpty(t, msgs)
	assert.Contains(t, msgs[0], "graph G cannot see w")
}

func TestBoolListsBindAsParameters(t *testing.T) {
	src := `
graph Pick(On each bool) (Out float64) {
	Out = On ? 1.0 : 2.0
}
flags := [true, false, true]
picked := foreach Pick(On: flags)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: picked)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []bool{true, false, true}, evaluate(t, instance, "flags", "Value"))
	assert.Equal(t, []float64{1, 2, 1}, evaluate(t, instance, "picked", "Out"))
}
