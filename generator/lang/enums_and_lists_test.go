package lang_test

import (
	"strings"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/EliCDavis/polyform/generator/enum"
)

func TestVectorFunctionsAndModulo(t *testing.T) {
	src := `
graph Measure(A vector3.Vector[float64], B vector3.Vector[float64], N int, X float64) (Length float64, Unit vector3.Vector[float64], Dot float64, Distance float64, Flat float64, Wrap int, Remainder float64) {
	Length = length(A)
	Unit = normalize(A)
	Dot = dot(A, B)
	Distance = distance(A, B)
	Flat = length((A.X, A.Y))
	Wrap = N % 8
	Remainder = X % 2.0
}
m := Measure(A: (3.0, 4.0, 0.0), B: (0.0, 1.0, 0.0), N: -3, X: 5.5)
folded := 17 % 5
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: m.Length, Height: m.Dot, Depth: m.Distance + m.Flat + m.Remainder, Welded: m.Wrap == folded), Children: [gltf.Model(Mesh: primitives.Cube(Width: m.Unit.X))])]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 5.0, evaluate(t, instance, "m", "Length"))
	assert.InDelta(t, 0.6, evaluate(t, instance, "m", "Unit").(vector3.Float64).X(), 1e-9)
	assert.Equal(t, 4.0, evaluate(t, instance, "m", "Dot"))
	assert.InDelta(t, 4.2426, evaluate(t, instance, "m", "Distance"), 1e-4)
	assert.Equal(t, 5.0, evaluate(t, instance, "m", "Flat"))
	assert.Equal(t, 5, evaluate(t, instance, "m", "Wrap"))
	assert.Equal(t, 1.5, evaluate(t, instance, "m", "Remainder"))
	assert.Equal(t, 2, evaluate(t, instance, "folded", "Value"))
}

func TestEnumListLiteralsBindAndIterate(t *testing.T) {
	src := `
enum Kind { Pawn, Rook, King }
graph Name(K each Kind) (Out string) {
	Out = enum.MemberName(Value: K)
}
kinds := [Kind.Rook, Kind.Pawn, Kind.King]
names := foreach Name(K: kinds)
inline := foreach Name(K: [Kind.King, Kind.Rook])
font := extrude.Font.Mono
fontName := enum.MemberName(Value: font)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: extrude.Text(Text: names, Font: font).Y)), arrays.Spread(Array: gltf.Model(Mesh: extrude.Text(Text: inline).Y)), gltf.Model(Mesh: extrude.Text(Text: fontName).Y)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []string{"Rook", "Pawn", "King"}, evaluate(t, instance, "names", "Out"))
	assert.Equal(t, []string{"King", "Rook"}, evaluate(t, instance, "inline", "Out"))
	assert.Equal(t, "Mono", evaluate(t, instance, "fontName", "Out"))
}

func TestEnumMembersAsTernaryBranches(t *testing.T) {
	src := `
enum Style { Classic, Modern }
graph Pick(S Style = Style.Classic) (Font string, Kind string) {
	Font = enum.MemberName(Value: S == Style.Classic ? extrude.Font.Mono : extrude.Font.SansBold)
	Kind = enum.MemberName(Value: S == Style.Classic ? Style.Modern : Style.Classic)
}
p := Pick()
q := Pick(S: Style.Modern)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: extrude.Text(Text: p.Font).Y), gltf.Model(Mesh: extrude.Text(Text: p.Kind).Y), gltf.Model(Mesh: extrude.Text(Text: q.Font).Y)]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, "Mono", evaluate(t, instance, "p", "Font"))
	assert.Equal(t, "Modern", evaluate(t, instance, "p", "Kind"))
	assert.Equal(t, "Sans Bold", evaluate(t, instance, "q", "Font"))
}

func TestEnumMembersNodeAndEnumIndex(t *testing.T) {
	src := `
enum Kind { Pawn, Rook, King }
graph Height(K each Kind) (Out float64) {
	Out = [1.0, 2.0, 3.0][K]
}
heights := foreach Height(K: enum.Members[Kind]())
fonts := enum.MemberName(Value: enum.Members[extrude.Font]())
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: heights))), arrays.Spread(Array: gltf.Model(Mesh: extrude.Text(Text: fonts).Y))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{1, 2, 3}, evaluate(t, instance, "heights", "Out"))
	assert.Contains(t, evaluate(t, instance, "fonts", "Out"), "Mono")
}

func TestIndexingAListOfNodesBuildsOnlyThePick(t *testing.T) {
	src := `
graph Pick(I int) (Out modeling.Mesh) {
	shapes := [primitives.Cube(), primitives.UvSphere(), primitives.Cylinder()]
	Out = shapes[I]
}
p := Pick(I: 1)
first := [primitives.Cube(Width: 2.0), primitives.UvSphere()][0]
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: p), gltf.Model(Mesh: first)]))
`
	result, err := compile(t, src)
	require.NoError(t, err)
	types := map[string]bool{}
	for _, n := range result.App.SubGraphs["Pick"].Nodes {
		types[n.Type] = true
	}
	for typ := range types {
		assert.NotContains(t, typ, "FromElements")
	}
	assert.Contains(t, strings.Join(keys(types), " "), "Switch")
	for _, n := range result.App.Nodes {
		assert.NotContains(t, n.Type, "UvSphere")
	}

	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.NotZero(t, evaluate(t, instance, "p", "Out").(modeling.Mesh).PrimitiveCount())
}

func TestListIntoAPortThatTakesOneIsACompileError(t *testing.T) {
	msgs := compileErrors(t, `
fonts := enum.Members[extrude.Font]()
x := extrude.Text(Text: "a", Font: fonts)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: x.Y)]))
`)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0], "3:36")
	assert.Contains(t, msgs[0], "takes one extrude.Font")
}

func TestImportedFileDiagnosticsNameTheirFile(t *testing.T) {
	opts := files(map[string][]byte{
		"lib/pieces.pf": []byte("graph Piece() (Out modeling.Mesh) {\n\tunused := 1.0\n\tOut = primitives.Cube(Widthh: 1.0)\n}\n"),
	})
	file, err := syntax.ParseFile("main.pf", "import \"lib/pieces.pf\"\nout := Producer(Name: \"x\", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: Piece())]))\n")
	require.NoError(t, err)
	_, err = lang.Compile(file, nodeCatalog(), opts)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "lib/pieces.pf:3:"), err.Error())
}

func TestListsIndexByMasksAndIndexLists(t *testing.T) {
	src := `
xs := [10.0, 20.0, 30.0, 40.0]
graph Pick(L []float64, T float64, Ts []float64) (Big []float64, Some []float64, At float64, Along []float64) {
	Big = L[L > 15.0]
	Some = L[[3, 0, 0]]
	At = L[floor(T)]
	Along = L[floor(Ts) + 1]
}
p := Pick(L: xs, T: 2.7, Ts: [0.5, 1.5])
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [arrays.Spread(Array: gltf.Model(Mesh: primitives.Cube(Width: arrays.Concat(Arrays: [p.Big, p.Some, p.Along]), Height: p.At)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, []float64{20, 30, 40}, evaluate(t, instance, "p", "Big"))
	assert.Equal(t, []float64{40, 10, 10}, evaluate(t, instance, "p", "Some"))
	assert.Equal(t, 30.0, evaluate(t, instance, "p", "At"))
	assert.Equal(t, []float64{20, 30}, evaluate(t, instance, "p", "Along"))
}

func TestNoneLeavesAnOptionalPartOut(t *testing.T) {
	src := `
graph Part(On bool) (Out gltf.PolyformModel) {
	extra := On ? gltf.Model(Mesh: primitives.UvSphere()) : none
	Out = gltf.Model(Mesh: primitives.Cube(), Children: [extra])
}
on := Part(On: true)
off := Part(On: false)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [on, off]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	writeGLB(t, instance, "x")

	msgs := compileErrors(t, `
a := true ? none : none
b := none
`)
	assert.Len(t, msgs, 2)
}

func TestGraphsReadConstantsFromTheRootAndImports(t *testing.T) {
	opts := files(map[string][]byte{
		"shared.pf": []byte("detail := 12\nup := (0.0, 1.0, 0.0)\nskipped := primitives.Cube()\n"),
	})
	src := `import "shared.pf"
dark := #402010
size := 2.0
graph Part(Colour coloring.Color = dark) (Out gltf.PolyformModel) {
	Out = gltf.Model(Mesh: primitives.UvSphere(Radius: size, Rows: detail), Material: gltf.Material(Color: Colour))
}
graph Spin() (Out quaternion.Quaternion) {
	Out = quaternion.FromTheta(Theta: 1.0, Direction: up)
}
part := Part()
spun := meshops.RotateAttribute3D(Mesh: primitives.Cube(), Amount: Spin())
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [part, gltf.Model(Mesh: spun)]))
`
	result, err := compileWith(t, src, opts)
	require.NoError(t, err)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0].String(), "shared.pf:3:1: skipped is ignored")
	assert.Contains(t, keys(result.App.SubGraphs["Spin"].Nodes), "up")
	assert.Contains(t, keys(result.App.SubGraphs["Part"].Nodes), "size")
	assert.Contains(t, keys(result.App.SubGraphs["Part"].Nodes), "detail")
	assert.Contains(t, string(result.App.SubGraphs["Part"].Nodes["Colour"].Literals["default"]), "402010")

	msgs := compileErrors(t, `
r := primitives.Cube()
graph G() (Out modeling.Mesh) {
	Out = r
}
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: G())]))
`)
	assert.Contains(t, msgs[0], "only constants are shared")
}
