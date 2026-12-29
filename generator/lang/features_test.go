package lang_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/EliCDavis/polyform/generator/persistence"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/generator/variable/variabletypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"

	_ "github.com/EliCDavis/polyform/math"
	_ "github.com/EliCDavis/polyform/math/sequence"
	_ "github.com/EliCDavis/polyform/math/vector2"
	_ "github.com/EliCDavis/polyform/math/vector3"
	_ "github.com/EliCDavis/polyform/modeling/extrude"
	_ "github.com/EliCDavis/polyform/nodes/arrays"
	_ "github.com/EliCDavis/polyform/nodes/logic"
)

func config() graph.Config {
	return graph.Config{TypeFactory: registry.Types(), VariableFactory: variabletypes.New}
}

func files(contents map[string][]byte) lang.Options {
	return lang.Options{
		Path: "main.pf",
		ReadFile: func(name string) ([]byte, error) {
			data, ok := contents[filepath.ToSlash(name)]
			if !ok {
				return nil, fmt.Errorf("no such file")
			}
			return data, nil
		},
	}
}

func compileWith(t *testing.T, src string, opts lang.Options) (lang.Result, error) {
	t.Helper()
	file, err := syntax.Parse(src)
	require.NoError(t, err)
	return lang.Compile(file, nodeCatalog(), opts)
}

func writeGLB(t *testing.T, instance *graph.Instance, producer string) {
	t.Helper()
	manifest, err := instance.Manifest(producer)
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, manifest.Entries[manifest.Main].Artifact.Write(&buf))
	assert.Equal(t, "glTF", buf.String()[:4])
}

const subgraphSource = `
// A faceted ball.
graph DiscoBall(Radius float64 = 1.0, Mat gltf.PolyformMaterial) (Out gltf.PolyformModel) {
	flattened := meshops.FlatNormals(Mesh: primitives.UvSphere(Radius: Radius * 2, Rows: 8))
	Out = gltf.Model(Mesh: flattened, Material: Mat)
}

mat := gltf.Material(Color: #c0c0c0)
disco := DiscoBall(Mat: mat)
out := Producer(Name: "disco.glb", Manifest: gltf.Manifest(Models: [disco]))
`

func TestSubgraphCompilesToDefinitionAndInstance(t *testing.T) {
	result, err := compileWith(t, subgraphSource, lang.Options{})
	require.NoError(t, err)

	def := result.App.SubGraphs["DiscoBall"]
	assert.Equal(t, "A faceted ball.", def.Description)
	radius := def.Nodes["Radius"]
	assert.Equal(t, "github.com/EliCDavis/polyform/generator/subgraph.InputNode", radius.Type)
	assert.JSONEq(t, `{"portName":"Radius","portType":"float64"}`, string(radius.Data))
	assert.JSONEq(t, "1", string(radius.Literals["default"]))
	model := def.Nodes[def.Nodes["Out"].AssignedInput["Value"].NodeId]
	assert.Contains(t, model.Type, "gltf.ModelNode")
	assert.Equal(t, "flattened", model.AssignedInput["Mesh"].NodeId)
	assert.Contains(t, def.Nodes, "Mat")

	disco := result.App.Nodes["disco"]
	assert.Equal(t, "subgraph/DiscoBall", disco.Type)
	assert.Equal(t, "mat", disco.AssignedInput["Mat"].NodeId)
	assert.NotContains(t, disco.AssignedInput, "Radius")
}

func TestBuildSubgraphProducesGLB(t *testing.T) {
	instance, warnings, err := lang.Build(subgraphSource, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	writeGLB(t, instance, "disco.glb")
}

func TestForEachSetsEachAndListsOutputs(t *testing.T) {
	src := `
graph Ball(Offset each vector3.Vector[float64]) (Out modeling.Mesh) {
	Out = meshops.TranslateAttribute3D(Mesh: primitives.UvSphere(Rows: 6), Amount: Offset)
}

offsets := [(0, 0, 0), (2, 0, 0), (4, 0, 0)]
balls := foreach Ball(Offset: offsets)
merged := meshops.Combine(Meshes: [arrays.Spread(Array: balls)])
out := Producer(Name: "balls.glb", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: merged)]))
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)
	balls := result.App.Nodes["balls"]
	assert.JSONEq(t, `{"each":true}`, string(balls.Data))
	assert.Equal(t, "offsets", balls.AssignedInput["Offset"].NodeId)
	assert.Contains(t, result.App.Nodes["offsets"].Type, "parameter.Value[[]github.com/EliCDavis/vector/vector3.Vector[float64]]")

	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	writeGLB(t, instance, "balls.glb")
}

func TestExpressionsCompileToMathNodes(t *testing.T) {
	src := `
size := Variable(Name: "Size", Value: 1.5)
twice := size * 2
sphere := primitives.UvSphere(Radius: twice + 0.5, Rows: 4 * 3, Columns: 10)
out := Producer(Name: "s.glb", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: sphere, Scale: (1, 1, 1) * size)]))
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)
	nodes := result.App.Nodes

	sphere := nodes["sphere"]
	assert.JSONEq(t, "12", string(sphere.Literals["Rows"]), "constant expressions fold")
	add := nodes[sphere.AssignedInput["Radius"].NodeId]
	assert.Contains(t, add.Type, "math.AddNode[float64]")
	assert.Equal(t, "Float", sphere.AssignedInput["Radius"].PortName)
	mul := nodes[add.AssignedInput["Values.0"].NodeId]
	assert.Contains(t, mul.Type, "math.MultiplyNode[float64]")
	assert.Equal(t, "size", mul.AssignedInput["Values.0"].NodeId)

	var scale persistence.Node
	for _, n := range nodes {
		if bytes.Contains([]byte(n.Type), []byte("vector3.Scale")) {
			scale = n
		}
	}
	require.NotEmpty(t, scale.Type)
	assert.JSONEq(t, `{"x":1,"y":1,"z":1}`, string(scale.Literals["Vector"]))
	assert.Equal(t, "size", scale.AssignedInput["Amount"].NodeId)

	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	writeGLB(t, instance, "s.glb")
}

func TestEnumsDeclareAndFeedPorts(t *testing.T) {
	src := `
// Shape of the tip.
enum Tip { Round, Flat }

style := Variable(Name: "Style", Value: Tip.Flat)
picked := Tip.Round

graph Pick(Kind Tip = Tip.Flat) (Out Tip) {
	Out = Kind
}

p := Pick(Kind: style)
q := Pick(Kind: picked)
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)
	assert.Equal(t, "Shape of the tip.", result.App.Enums["Tip"].Description)
	assert.Len(t, result.App.Enums["Tip"].Members, 2)

	var style struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	result.App.Variables.Traverse(func(path string, v persistence.Variable) bool {
		require.NoError(t, json.Unmarshal(v.Data, &style))
		return true
	})
	assert.Equal(t, "enum/Tip", style.Type)
	assert.Equal(t, "Flat", style.Value)

	kind := result.App.SubGraphs["Pick"].Nodes["Kind"]
	assert.JSONEq(t, `{"portName":"Kind","portType":"enum/Tip"}`, string(kind.Data))
	assert.JSONEq(t, `"Flat"`, string(kind.Literals["default"]))
}

func TestProfilesAndVariantSets(t *testing.T) {
	src := `
radius := Variable(Name: "Radius", Value: 1.0)
rows := Variable(Name: "Rows", Value: 8)
shape := VariableGroup(Name: "Shape", Variables: [radius, rows])

big := Profile(Name: "Big", Values: {radius: 3, rows: 16}, Default: true)
small := Profile(Name: "Small", Values: {radius: 0.5})
sweep := VariantSet(Name: "Sweep", Dimensions: [
	Range(Variable: radius, Min: 1, Max: 2, Samples: 3),
	Discrete(Variable: rows, Values: [4, 8]),
])

sphere := primitives.UvSphere(Radius: radius, Rows: rows)
out := Producer(Name: "s.glb", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: sphere)]))
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)

	assert.JSONEq(t, "3", string(result.App.Profiles["Big"].Data["Shape/Radius"]))
	assert.JSONEq(t, "16", string(result.App.Profiles["Big"].Data["Shape/Rows"]))
	assert.JSONEq(t, "0.5", string(result.App.Profiles["Small"].Data["Shape/Radius"]))

	values := map[string]string{}
	result.App.Variables.Traverse(func(path string, v persistence.Variable) bool {
		var data struct {
			Value json.RawMessage `json:"value"`
		}
		require.NoError(t, json.Unmarshal(v.Data, &data))
		values[path] = string(data.Value)
		return true
	})
	assert.Equal(t, map[string]string{"Shape/Radius": "3", "Shape/Rows": "16"}, values, "the default profile sets the starting values")

	dims := result.App.Variants["Sweep"].Dimensions
	assert.JSONEq(t, `{"type":"numericRange","data":{"min":1,"max":2,"samples":3}}`, string(dims["Shape/Radius"]))
	assert.JSONEq(t, `{"type":"discrete","data":{"values":[4,8]}}`, string(dims["Shape/Rows"]))

	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Big", "Small"}, keys(instance.Profiles().All()))
}

func TestEmbedLoadsFileIntoParameter(t *testing.T) {
	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))))

	src := `
//pf:embed textures/brick.png
brick := parameter.Image()
mat := gltf.Material(ColorTexture: gltf.Texture(Image: brick))
out := Producer(Name: "b.glb", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.UvSphere(), Material: mat)]))
`
	opts := files(map[string][]byte{"textures/brick.png": pngData.Bytes()})
	result, err := compileWith(t, src, opts)
	require.NoError(t, err)
	require.Len(t, result.Embeds, 1)
	assert.Equal(t, "brick", result.Embeds[0].NodeID)

	instance, _, err := lang.Build(src, config(), opts)
	require.NoError(t, err)
	writeGLB(t, instance, "b.glb")
}

func TestUnusedEmbedBuildsWithoutLoadingIt(t *testing.T) {
	src := "//pf:embed a.bin\nblob := parameter.File()\n"
	opts := files(map[string][]byte{"a.bin": []byte("data")})
	result, err := compileWith(t, src, opts)
	require.NoError(t, err)
	assert.Empty(t, result.Embeds)

	_, _, err = lang.Build(src, config(), opts)
	require.NoError(t, err)
}

func TestImportBringsGraphsIntoScope(t *testing.T) {
	src := `
import "./parts/ball.pf"

out := Producer(Name: "b.glb", Manifest: gltf.Manifest(Models: [Ball(Radius: 2)]))
`
	opts := files(map[string][]byte{
		"parts/ball.pf": []byte("import \"./mesh.pf\"\ngraph Ball(Radius float64) (Out gltf.PolyformModel) {\n\tOut = gltf.Model(Mesh: Sphere(Radius: Radius))\n}\nignored := 1\n"),
		"parts/mesh.pf": []byte("graph Sphere(Radius float64) (Out modeling.Mesh) {\n\tOut = primitives.UvSphere(Radius: Radius)\n}\n"),
	})
	result, err := compileWith(t, src, opts)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Ball", "Sphere"}, keys(result.App.SubGraphs))
	assert.NotContains(t, result.App.Nodes, "ignored")

	instance, _, err := lang.Build(src, config(), opts)
	require.NoError(t, err)
	writeGLB(t, instance, "b.glb")
}

func TestVariableInsideGraphWarns(t *testing.T) {
	src := `
radius := Variable(Name: "Radius", Value: 1.0)
graph G() (Out modeling.Mesh) {
	Out = primitives.UvSphere(Radius: radius)
}
out := Producer(Name: "g.glb", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: G())]))
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0].Message, "graph G reads variable radius directly")
	assert.Equal(t, "Radius", *result.App.SubGraphs["G"].Nodes["radius"].Variable)
}

func TestFeatureErrors(t *testing.T) {
	tests := map[string]string{
		"graph A() (Out float64) {\n\tOut = A()\n}":                                       "2:8: graph A calls itself, directly or through another graph",
		"graph A() (Out float64) {\n\tY = 1\n}":                                           "2:2: graph A has no result Y; declare it in the result list",
		"graph A() (Out float64) {\n}":                                                    "1:12: graph A never assigns result Out",
		"enum E { A }\nx := E.B":                                                          "2:8: enum E has no member B; it has A",
		"graph A() (Out float64) {\n\tv := Variable(Name: \"V\", Value: 1)\n\tOut = v\n}": "2:7: Variable belongs at the top level, not inside graph A",
		"n := primitives.UvSphere()\ngraph A() (Out float64) {\n\tOut = n\n}":             "3:8: graph A cannot see n; only constants are shared, so pass it in as a parameter",
		"graph A(X each float64) (Out float64) {\n\tOut = X\n}\na := foreach A(X: 1)":     "4:16: each parameter X needs a list",
		"x := primitives.UvSphere(Radius: \"a\" * 2)":                                     "1:38: cannot apply * to string and int",
		"x := Variable(Name: \"a/b\", Value: 1)":                                          "1:15: group variables with VariableGroup instead of a / in the name",
		"a := Variable(Name: \"A\", Value: 1)\ng := VariableGroup(Name: \"G\", Variables: [a])\nh := VariableGroup(Name: \"H\", Variables: [a])": "3:43: a is already in group g",
		"x := Range(Variable: y)":                                      "1:6: Range only belongs inside VariantSet(Dimensions: [...])",
		"graph Range() (Out float64) {\n\tOut = 1.0\n}":                "1:1: Range is reserved; pick another name",
		"x := primitives.Cube(Welded: 1.0 && true)":                    "1:34: && takes bools, not float64 and bool",
		"x := primitives.Cube(Welded: !1.0)":                           "1:30: ! takes a bool, not float64",
		"x := primitives.Cube(Welded: (1.0, 2.0) < 1.0)":               "1:41: < compares numbers, not vector2.Vector[float64] and float64",
		"Producer := 1.0":                                              "1:1: Producer is reserved; pick another name",
		"graph A(Profile float64) (Out float64) {\n\tOut = Profile\n}": "1:9: Profile is reserved; pick another name",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, compileErrors(t, src), want)
		})
	}
}

func evaluate(t *testing.T, instance *graph.Instance, id, port string) any {
	t.Helper()
	require.True(t, instance.HasNodeWithId(id), "no node %s", id)
	out, ok := instance.Node(id).Outputs()[port]
	require.True(t, ok, "%s has no output %s", id, port)
	method := reflect.ValueOf(out).MethodByName("Value")
	require.True(t, method.IsValid(), "%s.%s exposes no value", id, port)
	return method.Call(nil)[0].Interface()
}

func TestArithmeticLiftsOverLists(t *testing.T) {
	src := `
i := sequence.Linear(Start: 0.0, End: 2.0, Samples: 3)
h := (i + 1.0) * 2.0 - i / 2.0
p := vector3.New[float64](X: h, Y: 1.0, Z: 0.0) * 3.0
width := math.Add[float64](Values: [1.0, 2.0])
cube := primitives.Cube(Width: width.Float).Out
cubes := gltf.Model(Mesh: cube, Translation: p)
w := Variable(Name: "W", Value: 1.0)
spread := w + [0.5, -0.5]
extra := gltf.Model(Mesh: primitives.Cube(Width: spread))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: cubes), arrays.Spread(Array: extra)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{2, 3.5, 5}, evaluate(t, instance, "h", "Float"))
	assert.Equal(t, []float64{1.5, 0.5}, evaluate(t, instance, "spread", "Float"))
	assert.True(t, instance.HasNodeWithId("cube"))
	assert.True(t, instance.HasNodeWithId("p"))
}

func TestSelectLiteralTakesTheOtherBranchType(t *testing.T) {
	src := `
show := Variable(Name: "Show", Value: false)
width := Variable(Name: "Width", Value: 4.0)
reach := logic.Select(Condition: show, A: width * 0.5 + 2.5, B: -1000.0) + 1.0
cube := primitives.Cube(Width: reach)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: cube)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, -999.0, evaluate(t, instance, "reach", "Float"))
}

func TestComputedTuplesAndListsBuildNodes(t *testing.T) {
	src := `
m := Variable(Name: "M", Value: 2.0)
p := (1.0, m, m * 2.0)
vals := [m, 1.0, m * 3.0]
pts := [(0.0, 0.0), (m, 1.0)]
box := vector2.Bounds(Points: pts)
range := math.Bounds(Values: vals)
moved := meshops.TranslateAttribute3D(Mesh: primitives.Cube(Width: range.Max, Height: box.Size.X, Depth: p.Z), Amount: p)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: moved)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, vector3.New(1.0, 2.0, 4.0), evaluate(t, instance, "p", "Out"))
	assert.Equal(t, []float64{2, 1, 6}, evaluate(t, instance, "vals", "Out"))
	assert.Equal(t, []vector2.Float64{vector2.New(0.0, 0.0), vector2.New(2.0, 1.0)}, evaluate(t, instance, "pts", "Out"))
}

func TestGraphTakesAndReturnsNestedLists(t *testing.T) {
	src := `
graph Runs(Values []float64, Size int = 2) (Out [][]float64) {
	Out = arrays.Chunk(Array: Values, Size: Size)
}
graph Firsts(Runs [][]float64) (Out []float64) {
	Out = arrays.Flatten(Arrays: Runs)
}
r := Runs(Values: [1.0, 2.0, 3.0])
f := Firsts(Runs: r)
range := math.Bounds(Values: f)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: range.Max))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, [][]float64{{1, 2}, {3}}, evaluate(t, instance, "r", "Out"))
	assert.Equal(t, []float64{1, 2, 3}, evaluate(t, instance, "f", "Out"))
}

func TestGoEnumMembersDropSpacesAndTakeTheirPackage(t *testing.T) {
	src := `
label := extrude.Text(Text: "Hi", Font: Font.SansBold, Align: extrude.Align.Center, Depth: 0.1)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: label.Z)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Positive(t, evaluate(t, instance, "label", "Z").(modeling.Mesh).PrimitiveCount())
}

func TestFieldsReadThroughSelectNodes(t *testing.T) {
	src := `
graph Height(At vector3.Vector[float64], Place trs.TRS) (Out float64) {
	Out = At.Y + Place.Position.Y
}
lifted := sequence.Linear(Start: 0.0, End: 1.0, Samples: 2)
pts := vector3.New[float64](X: lifted, Y: lifted * 2.0, Z: 0.0)
ys := pts.Y
h := Height(At: (1.0, 2.0, 3.0), Place: trs.New(Position: (0.0, 5.0, 0.0)))
cubes := gltf.Model(Mesh: primitives.Cube(Width: h, Height: ys))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: cubes)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 7.0, evaluate(t, instance, "h", "Out"))
	assert.Equal(t, []float64{0, 2}, evaluate(t, instance, "ys", "Y"))

	_, err = compile(t, "v := Variable(Name: \"V\", Value: (1.0, 2.0))\nx := v.Q\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "a vector2.Vector[float64] has no field Q")
}

func TestListIndexing(t *testing.T) {
	src := `
n := Variable(Name: "N", Value: 1)
lifted := sequence.Linear(Start: 0.0, End: 4.0, Samples: 3)
second := lifted[n]
last := lifted[-1]
fixed := [3.0, 5.0][1]
pts := [(0.0, 1.0), (2.0, 3.0)]
size := vector2.New[float64](X: second + last + fixed, Y: pts[n].Y)
grid := vector2.Bounds(Points: [size, (0.0, 0.0)])
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: grid.Size.X, Height: grid.Size.Y))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 2.0, evaluate(t, instance, "second", "Out"))
	assert.Equal(t, 4.0, evaluate(t, instance, "last", "Out"))
	assert.Equal(t, vector2.New(11.0, 3.0), evaluate(t, instance, "size", "Out"))
}

func TestVectorDividesByAComputedNumber(t *testing.T) {
	src := `
n := Variable(Name: "N", Value: 4.0)
v := (2.0, 8.0, 0.0) / n
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: meshops.TranslateAttribute3D(Mesh: primitives.Cube(), Amount: v))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, vector3.New(0.5, 2.0, 0.0), evaluate(t, instance, "v", "Float 64"))
}

func TestTranslateAttributeTakesAListOfOffsets(t *testing.T) {
	src := `
xs := sequence.Linear(Start: 0.0, End: 2.0, Samples: 3)
moved := meshops.TranslateAttribute2D(Mesh: primitives.Cube(), Amount: (xs, 0.0))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: moved))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	meshes := evaluate(t, instance, "moved", "Out").([]modeling.Mesh)
	require.Len(t, meshes, 3)
	for i, m := range meshes {
		assert.InDelta(t, float64(i), minU(m), 1e-9)
	}
}

func minU(m modeling.Mesh) float64 {
	least := math.Inf(1)
	m.ScanFloat2Attribute(modeling.TexCoordAttribute, func(_ int, uv vector2.Float64) { least = min(least, uv.X()) })
	return least
}

func TestScaleAttributeTakesAListOfAmountsAndShiftsUVs(t *testing.T) {
	src := `
s := sequence.Linear(Start: 1.0, End: 3.0, Samples: 3)
shifted := meshops.TranslateAttribute2D(Mesh: primitives.Cube(), Amount: (0.5, 0.0))
scaled := meshops.ScaleAttribute2D(Mesh: shifted, Amount: (s, 1.0))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: scaled))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	meshes := evaluate(t, instance, "scaled", "Out").([]modeling.Mesh)
	require.Len(t, meshes, 3)
	for i, m := range meshes {
		assert.InDelta(t, 0.5*float64(i+1), minU(m), 1e-9)
	}
}

func TestNestedConstantListBinds(t *testing.T) {
	src := `
graph Widest(Paths [][]vector2.Vector[float64]) (Out float64) {
	box := vector2.Bounds(Points: arrays.Flatten(Arrays: Paths))
	Out = box.Size.X
}
paths := [[(0.0, 0.0), (1.0, 0.0)], [(2.0, 1.0), (3.0, 1.0), (4.0, 2.0)]]
w := Widest(Paths: paths)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: w))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, [][]vector2.Float64{
		{vector2.New(0.0, 0.0), vector2.New(1.0, 0.0)},
		{vector2.New(2.0, 1.0), vector2.New(3.0, 1.0), vector2.New(4.0, 2.0)},
	}, evaluate(t, instance, "paths", "Out"))
	assert.Equal(t, 4.0, evaluate(t, instance, "w", "Out"))
}

func TestTupleReadsAGraphParameter(t *testing.T) {
	src := `
graph Lift(M float64) (Out vector3.Vector[float64]) {
	Out = (0.0, M, 0.0) * 2.0
}
l := Lift(M: 1.5)
moved := meshops.TranslateAttribute3D(Mesh: primitives.Cube(), Amount: l)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: moved)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, vector3.New(0.0, 3.0, 0.0), evaluate(t, instance, "l", "Out"))
}

func TestListIntoALiftedInputMakesAListOutput(t *testing.T) {
	src := `
cubes := primitives.Cube(Width: [1.0, 2.0, 3.0])
last := cubes[-1]
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: last)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	mesh := evaluate(t, instance, "last", "Out").(modeling.Mesh)
	assert.InDelta(t, 3.0, mesh.BoundingBox(modeling.PositionAttribute).Size().X(), 1e-9)
}

func TestUnusedListDefaultStillLoads(t *testing.T) {
	src := `
graph G(Pts []float64 = [1.0, 2.0], A float64 = 1.0) (Out float64) {
	Out = A
}
w := G()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: w))]))
`
	_, _, err := lang.Build(src, config())
	require.NoError(t, err)
}

func TestListLiteralResultTakesTheResultType(t *testing.T) {
	src := `
graph G() (Out []float64) {
	Out = [1, 2]
}
g := G()
w := arrays.Index(Array: g, Index: 1)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: w))]))
`
	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Equal(t, []float64{1, 2}, evaluate(t, instance, "g", "Out"))
}

func TestConstantFoldsMatchTheirNodes(t *testing.T) {
	src := `
lines := repeat.Line(Samples: round(3.6))
x := 1.0 > 0.5 ? 1 : 2.5
c := clamp(0.0, 3.0, 1.0)
m := repeat.Mesh(Mesh: primitives.Cube(Width: x * c), Transforms: lines)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: m)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Len(t, evaluate(t, instance, "lines", "Out"), 4)
	assert.Equal(t, 1.0, evaluate(t, instance, "c", "Value"))
}

func TestConditionalWithMixedNumberBranches(t *testing.T) {
	src := `
on := sequence.Linear(Start: 0.0, End: 1.0, Samples: 2) > 0.5
x := 1.0 > 0.5 ? 1 : 2.5
y := on ? 1 : 2.5
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: y * x)))]))
`
	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Equal(t, []float64{2.5, 1}, evaluate(t, instance, "y", "Out"))
}

func TestConditionalOverAListAppliesAScalarBranchToEveryElement(t *testing.T) {
	src := `
graph Heights(First float64 = 4.0, Upper float64 = 2.0) (Out []float64, Flipped []float64, Both []float64) {
	t := sequence.Linear(Start: 0.0, End: 1.0, Samples: 3)
	first := t < 0.25
	Out = first ? First : Upper * (1.0 - 0.5 * t)
	Flipped = first ? Upper * t : First
	Both = first ? First : Upper
}
h := Heights()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: h.Out, Height: h.Flipped, Depth: h.Both)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{4, 1.5, 1}, evaluate(t, instance, "h", "Out"))
	assert.Equal(t, []float64{0, 4, 4}, evaluate(t, instance, "h", "Flipped"))
	assert.Equal(t, []float64{4, 2, 2}, evaluate(t, instance, "h", "Both"))
}

func TestAppendTakesLiteralElements(t *testing.T) {
	src := `
xs := sequence.Linear(Start: 1.0, End: 2.0, Samples: 2)
more := arrays.Append(Array: xs, Elements: [0.0, 5.0])
one := arrays.Append(Array: xs, Elements: 7.0)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: more, Height: one)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{1, 2, 0, 5}, evaluate(t, instance, "more", "Out"))
	assert.Equal(t, []float64{1, 2, 7}, evaluate(t, instance, "one", "Out"))
}

func TestMathBuiltinsReadTheOutputTheirUseWants(t *testing.T) {
	src := `
graph Ring(Radius float64 = 2.0, Tile float64 = 4.0) (Count int, Around float64, Low float64, Top float64) {
	Count = round(2.0 * pi * Radius / Tile)
	Around = max(round(2.0 * pi * Radius / Tile), 1.0)
	Low = clamp(min(Radius, 1.5, 3.0), 0.0, abs(-Radius))
	Top = max([1.0, Radius, 0.5]) + floor(2.7) + ceil(0.2) + sqrt(16.0)
}
r := Ring()
folded := max(2, 3)
floor := floor(4.5)
cube := primitives.Cube(Width: r.Around + floor, Height: r.Low, Depth: r.Top, Dimensions: min(r.Count, folded))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: cube)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 4.0, evaluate(t, instance, "floor", "Value"))
	assert.Equal(t, 3, evaluate(t, instance, "r", "Count"))
	assert.Equal(t, 3.0, evaluate(t, instance, "r", "Around"))
	assert.Equal(t, 1.5, evaluate(t, instance, "r", "Low"))
	assert.Equal(t, 9.0, evaluate(t, instance, "r", "Top"))
	assert.Equal(t, 3, evaluate(t, instance, "folded", "Value"))
}

func TestRoundingInsideAnIntegerUseStaysAnInteger(t *testing.T) {
	src := `
graph Pick(Steps int = 4) (Clamped []float64, Capped []float64) {
	P := sequence.Linear(Start: 0.0, End: 3.0, Samples: Steps)
	u := sequence.Linear(Start: -0.5, End: 4.5, Samples: 3)
	Clamped = P[clamp(floor(u), 0, Steps - 1)]
	Capped = P[min(max(ceil(u), 0), Steps - 1)]
}
p := Pick()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: p.Clamped, Height: p.Capped)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{0, 2, 3}, evaluate(t, instance, "p", "Clamped"))
	assert.Equal(t, []float64{0, 2, 3}, evaluate(t, instance, "p", "Capped"))
}

func TestConditionalPicksABranch(t *testing.T) {
	src := `
graph Pick(On bool, A float64 = 1.0) (Out float64, Shape modeling.Mesh) {
	Out = On ? A * 2.0 : 0.5
	Shape = On ? primitives.Cube(Width: A) : meshops.Combine()
}
on := Pick(On: true, A: 3.0)
off := Pick(A: 3.0)
xs := sequence.Linear(Start: 0.0, End: 3.0, Samples: 4)
picked := xs > 1.5 ? xs : 0.0
always := true ? 4.0 : 5.0
a := gltf.Model(Mesh: primitives.Cube(Width: picked))
b := gltf.Model(Mesh: on.Shape)
c := gltf.Model(Mesh: off.Shape)
d := gltf.Model(Mesh: primitives.Cube(Width: on.Out, Height: off.Out, Depth: always))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: a), b, c, d]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 6.0, evaluate(t, instance, "on", "Out"))
	assert.Equal(t, 0.5, evaluate(t, instance, "off", "Out"))
	assert.Equal(t, []float64{0, 0, 2, 3}, evaluate(t, instance, "picked", "Out"))
	assert.Equal(t, 4.0, evaluate(t, instance, "always", "Value"))
	assert.Equal(t, 0, evaluate(t, instance, "off", "Shape").(modeling.Mesh).PrimitiveCount())
	assert.NotZero(t, evaluate(t, instance, "on", "Shape").(modeling.Mesh).PrimitiveCount())
}

func TestEnumValuesCompareWithMembers(t *testing.T) {
	src := `
enum Style { Round, Square }
graph Is(S Style = Style.Round) (Square bool, Round bool) {
	Square = S == Style.Square
	Round = !(Style.Round != S)
}
a := Is(S: Style.Square)
b := Is()
x := gltf.Model(Mesh: primitives.Cube(Welded: a.Square), Children: [gltf.Model(Mesh: primitives.Cube(Welded: b.Round))])
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [x]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, true, evaluate(t, instance, "a", "Square"))
	assert.Equal(t, false, evaluate(t, instance, "a", "Round"))
	assert.Equal(t, false, evaluate(t, instance, "b", "Square"))
	assert.Equal(t, true, evaluate(t, instance, "b", "Round"))
}

func TestListSlices(t *testing.T) {
	src := `
xs := [1.0, 2.0, 3.0, 4.0]
mid := xs[1:3]
graph Ends(L []float64) (Rest []float64, Head []float64, Last []float64) {
	Rest = L[1:]
	Head = L[:-1]
	Last = L[-2:]
}
e := Ends(L: xs)
all := arrays.Concat(Arrays: [mid, e.Rest, e.Head, e.Last])
a := gltf.Model(Mesh: primitives.Cube(Width: all))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: a)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{2, 3}, evaluate(t, instance, "mid", "Out"))
	assert.Equal(t, []float64{2, 3, 4}, evaluate(t, instance, "e", "Rest"))
	assert.Equal(t, []float64{1, 2, 3}, evaluate(t, instance, "e", "Head"))
	assert.Equal(t, []float64{3, 4}, evaluate(t, instance, "e", "Last"))
}

func TestListSlicesMatchPythonBoundsWhenWired(t *testing.T) {
	src := `
xs := [1.0, 2.0, 3.0, 4.0]
graph Cut(L []float64, Lo int, Hi int) (Wired []float64, Fixed []float64) {
	Wired = L[Lo:Hi]
	Fixed = L[-9:-2]
}
before := Cut(L: xs, Lo: -9, Hi: -2)
inner := Cut(L: xs, Lo: 1, Hi: -1)
crossed := Cut(L: xs, Lo: 3, Hi: 1)
past := Cut(L: xs, Lo: -1, Hi: 9)
short := Cut(L: xs, Lo: 0, Hi: -9)
all := arrays.Concat(Arrays: [before.Wired, before.Fixed, inner.Wired, crossed.Wired, past.Wired, short.Wired])
a := gltf.Model(Mesh: primitives.Cube(Width: all))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: a)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{1, 2}, evaluate(t, instance, "before", "Wired"))
	assert.Equal(t, []float64{1, 2}, evaluate(t, instance, "before", "Fixed"))
	assert.Equal(t, []float64{2, 3}, evaluate(t, instance, "inner", "Wired"))
	assert.Empty(t, evaluate(t, instance, "crossed", "Wired"))
	assert.Equal(t, []float64{4}, evaluate(t, instance, "past", "Wired"))
	assert.Empty(t, evaluate(t, instance, "short", "Wired"))
}

func TestGraphBodyReadsItsOwnResults(t *testing.T) {
	src := `
graph Span(X0 float64, X1 float64) (Start float64, End float64, Width float64, Wide bool) {
	Start = math.Min[float64](In: [X0, X1]).Float64
	End = math.Max[float64](In: [X0, X1]).Float64
	width := End - Start
	Width = width
	Wide = Width > 3.0
}
s := Span(X0: 5.0, X1: 1.0)
cube := primitives.Cube(Width: s.Width, Welded: s.Wide)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: cube)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 4.0, evaluate(t, instance, "s", "Width"))
	assert.Equal(t, true, evaluate(t, instance, "s", "Wide"))
}

func TestGraphParameterTakesAListDefault(t *testing.T) {
	src := `
graph Widest(Points []vector2.Vector[float64] = [(0.0, 0.0), (3.0, 1.0)]) (Out float64) {
	Out = vector2.Bounds(Points: Points).Size.X
}
w := Widest()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: w))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 3.0, evaluate(t, instance, "w", "Out"))
}

func TestOmittedParameterWithoutDefaultReadsZero(t *testing.T) {
	src := `
graph Shift(X float64, By float64) (Out float64) {
	Out = X + By
}
s := Shift(X: 3.0)
w := s + 1.0
cube := primitives.Cube(Width: w)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: cube)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 4.0, evaluate(t, instance, "w", "Float"))
}

func TestBareReferenceReadsTheOnlyOutput(t *testing.T) {
	_, err := compile(t, "a := texturing.OneMinus()\nb := texturing.OneMinus(Texture: a)\n")
	require.NoError(t, err)
}

func TestComparisonAndLogicOperators(t *testing.T) {
	src := `
i := sequence.Linear(Start: 0.0, End: 3.0, Samples: 4)
big := i > 1.5
small := i <= 1.0
either := big || small && i != 0.0
middle := !big && i > 0.5
chain := big && i >= 0.0 && i < 10.0
two := 2 == math.Add[int](Values: [1, 1]).Int
a := gltf.Model(Mesh: primitives.Cube(Width: arrays.Filter(Array: i, Keep: either).Kept))
b := gltf.Model(Mesh: primitives.Cube(Width: arrays.Filter(Array: i, Keep: middle).Kept))
c := gltf.Model(Mesh: primitives.Cube(Width: arrays.Filter(Array: i, Keep: chain).Kept, Welded: two))
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: a), arrays.Spread(Array: b), arrays.Spread(Array: c)]))
`
	result, err := compileWith(t, src, lang.Options{})
	require.NoError(t, err)
	chain := result.App.Nodes["chain"]
	assert.Contains(t, chain.Type, "logic.AndNode")
	assert.Len(t, chain.AssignedInput, 3, "a chain of && is one node")

	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []bool{false, false, true, true}, evaluate(t, instance, "big", "Greater"))
	assert.Equal(t, []bool{true, true, false, false}, evaluate(t, instance, "small", "Less Or Equal"))
	assert.Equal(t, []bool{false, true, true, true}, evaluate(t, instance, "either", "Out"))
	assert.Equal(t, []bool{false, true, false, false}, evaluate(t, instance, "middle", "Out"))
	assert.Equal(t, []bool{false, false, true, true}, evaluate(t, instance, "chain", "Out"))
	assert.Equal(t, true, evaluate(t, instance, "two", "Equal"))
}

func TestConstantVectorsAddAsVectors(t *testing.T) {
	src := `
sum := (1.0, 2.0, 3.0) + (3.0, 4.0, 5.0)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: sum.Y))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, vector3.New(4.0, 6.0, 8.0), evaluate(t, instance, "sum", "Out"))
}
