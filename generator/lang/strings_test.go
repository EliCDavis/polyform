package lang_test

import (
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/EliCDavis/polyform/nodes/text"
)

func TestStringsCompareSplitAndLookUp(t *testing.T) {
	src := `
legends := ["Esc", "1", "Tab", "2"]
base := ["1", "2", "3"]
isEsc := legends == "Esc"
notTab := legends != "Tab"
at := arrays.IndexOf(Array: base, Value: "2")
words := text.Split(Text: "POLY FORM")
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [
	arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: isEsc ? 1.0 : 2.0))),
	arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: notTab ? 1.0 : 2.0))),
	gltf.Model(Mesh: primitives.Cube(Width: at.Index > 0 ? 1.0 : 2.0)),
	arrays.Spread(Array: gltf.Model(Mesh: extrude.Text(Text: words).Z)),
]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []bool{true, false, false, false}, evaluate(t, instance, "isEsc", "Equal"))
	assert.Equal(t, []bool{true, true, false, true}, evaluate(t, instance, "notTab", "Not Equal"))
	assert.Equal(t, 1, evaluate(t, instance, "at", "Index"))
	assert.Equal(t, []string{"POLY", "FORM"}, evaluate(t, instance, "words", "Out"))
}
