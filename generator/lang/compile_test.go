package lang_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/EliCDavis/polyform/generator/persistence"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/generator/variable/variabletypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/EliCDavis/polyform/formats/gltf"
	_ "github.com/EliCDavis/polyform/generator/parameter"
	_ "github.com/EliCDavis/polyform/modeling/meshops"
	_ "github.com/EliCDavis/polyform/modeling/primitives"
)

func compile(t *testing.T, src string) (lang.Result, error) {
	t.Helper()
	file, err := syntax.Parse(src)
	require.NoError(t, err)
	return lang.Compile(file, nodeCatalog())
}

func nodeCatalog() *catalog.Catalog {
	return catalog.New(registry.Types())
}

func keys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func compileErrors(t *testing.T, src string) []string {
	t.Helper()
	_, err := compile(t, src)
	require.Error(t, err)
	var msgs []string
	for _, e := range err.(syntax.Diagnostics) {
		msgs = append(msgs, e.String())
	}
	return msgs
}

const discoSource = `// Name: Disco Ball

radius := Variable(Name: "Radius", Description: "Ball radius", Value: 1)
ball := VariableGroup(Name: "Ball", Variables: [radius])
columns := 24

sphere := primitives.UvSphere(Radius: radius, Columns: columns, Rows: 12)
mat := gltf.Material(Color: #4b4848, MetallicFactor: 1, RoughnessFactor: 0)
model := gltf.Model(
	Mesh: meshops.FlatNormals(Mesh: sphere),
	Material: mat,
)
out := Producer(Name: "disco.glb", Manifest: gltf.Manifest(Models: [model]))

unused := primitives.UvSphere(Radius: 2)
`

func TestCompileDiscoBallNodes(t *testing.T) {
	result, err := compile(t, discoSource)
	require.NoError(t, err)
	app := result.App

	assert.Equal(t, "Disco Ball", app.Name)
	assert.ElementsMatch(t, []string{"radius", "columns", "sphere", "mat", "model", "Anon-Node-1", "Anon-Node-2"}, keys(app.Nodes))

	sphere := app.Nodes["sphere"]
	assert.Equal(t, "radius", sphere.AssignedInput["Radius"].NodeId)
	assert.Equal(t, "Value", sphere.AssignedInput["Radius"].PortName)
	assert.Equal(t, "columns", sphere.AssignedInput["Columns"].NodeId)
	assert.JSONEq(t, "12", string(sphere.Literals["Rows"]))

	assert.Equal(t, "Anon-Node-1", app.Nodes["model"].AssignedInput["Mesh"].NodeId)
	assert.Equal(t, "Out", app.Nodes["model"].AssignedInput["Mesh"].PortName)
	assert.Equal(t, "model", app.Nodes["Anon-Node-2"].AssignedInput["Models.0"].NodeId)
	assert.JSONEq(t, `"#4b4848"`, string(app.Nodes["mat"].Literals["Color"]))

	assert.Equal(t, "Anon-Node-2", app.Producers["disco.glb"].NodeID)

	assert.Equal(t, "Ball/Radius", *app.Nodes["radius"].Variable)
	var radiusVar struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
	}
	assert.JSONEq(t, "1", string(app.Nodes["mat"].Literals["Metallic Factor"]))

	app.Variables.Traverse(func(path string, v persistence.Variable) bool {
		assert.Equal(t, "Ball/Radius", path)
		assert.Equal(t, "Ball radius", v.Description)
		require.NoError(t, json.Unmarshal(v.Data, &radiusVar))
		return true
	})
	assert.Equal(t, "float64", radiusVar.Type, "an int literal feeding only float ports becomes a float variable")

	require.Len(t, result.Warnings, 1)
	assert.Equal(t, "15:1: unused feeds no producer, so no node was created for it", result.Warnings[0].String())
}

func TestBuildDiscoBallProducesGLB(t *testing.T) {
	instance, _, err := lang.Build(discoSource, graph.Config{
		TypeFactory:     registry.Types(),
		VariableFactory: variabletypes.New,
	})
	require.NoError(t, err)

	manifest, err := instance.Manifest("disco.glb")
	require.NoError(t, err)
	entry, ok := manifest.Entries[manifest.Main]
	require.True(t, ok)

	var buf bytes.Buffer
	require.NoError(t, entry.Artifact.Write(&buf))
	assert.Equal(t, "glTF", buf.String()[:4])
}

func TestCompileErrors(t *testing.T) {
	tests := map[string]string{
		"x := primitives.UvSpher(Radius: 1)":                                   "1:6: unknown node type primitives.UvSpher; did you mean primitives.UvSphere",
		"x := primitives.UvSphere(Radiu: 1)":                                   "1:26: primitives.UvSphere has no input Radiu; it has Columns, Radius, Rows, Weld",
		"x := primitives.UvSphere(Rows: 1.5)":                                  "1:32: primitives.UvSphere.Rows (int) needs an integer",
		"x := primitives.UvSphere(Radius: y)":                                  "1:34: y is not declared",
		"m := gltf.Model()\nx := meshops.FlatNormals(Mesh: m.Mesh)":            "2:34: m has no output Mesh; it has Out",
		"a := gltf.SamplerWrap()\nb := gltf.Sampler(WrapS: a)":                 "2:26: a has several outputs; name one: a.ClampToEdge, a.MirroredRepeat, a.Repeat",
		"a := meshops.FlatNormals(Mesh: b)\nb := meshops.FlatNormals(Mesh: a)": "2:32: a refers to itself through its own inputs",
		"x := 1\nx := 2": "2:1: x is already declared at 1:1",
		"graph G() (Out modeling.Mesh) {\n\tOut = meshops.FlatNormals(Mesh: Out)\n}":    "2:34: Out refers to itself through its own inputs",
		"graph G(A float64) (Out float64) {\n\tOut = round(A, 2.0)\n}":                  "2:8: round takes one value, not 2",
		"graph G(A float64) (Out float64) {\n\tOut = A ? 1.0 : 2.0\n}":                  "2:10: ? needs a bool before it, not float64",
		"enum E { P, Q }\ngraph G(A E) (Out bool) {\n\tOut = A == 1\n}":                 "3:10: == compares an enum with a member like Enum.Member",
		"graph G(A float64) (Out float64) {\n\tOut = A[1:]\n}":                          "2:9: only a list can be sliced, and this is a float64",
		"enum E { P, Q }\nenum F { Q }\ngraph G(A E) (Out bool) {\n\tOut = A == F.Q\n}": "4:15: F.Q is a member of F, not of E",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, compileErrors(t, src), want)
		})
	}
}
