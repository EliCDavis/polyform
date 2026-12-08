package lang_test

import (
	"strings"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDerivedConstantReadsTheRootNameAGraphParameterHides(t *testing.T) {
	src := `
width := 2.0
half := width / 2.0
quarter := half / 2.0
graph Sum(width float64, half float64) (Out float64) {
	Out = quarter + half + width
}
s := Sum(width: 10.0, half: 100.0)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: s))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 110.5, evaluate(t, instance, "s", "Out"))
}

func TestIntegerConstantsDivideAsTheirNodesDo(t *testing.T) {
	src := `
graph Halves(N int) (Wired int, Folded int, Negative int) {
	Wired = N / 2
	Folded = 7 / 2
	Negative = -7 / 2
}
h := Halves(N: 7)
sphere := primitives.UvSphere(Rows: 12 / 2, Radius: h.Wired + h.Folded + h.Negative)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: sphere)]))
`
	result, err := compile(t, src)
	require.NoError(t, err)
	assert.JSONEq(t, "6", string(result.App.Nodes["sphere"].Literals["Rows"]))

	instance, _, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Equal(t, 3, evaluate(t, instance, "h", "Wired"))
	assert.Equal(t, 3, evaluate(t, instance, "h", "Folded"))
	assert.Equal(t, -3, evaluate(t, instance, "h", "Negative"))
}

func TestUnknownNamesAndMembersAreCompileErrors(t *testing.T) {
	tests := map[string]string{
		"sphere := primitives.UvSphere()\nm := meshops.FlatNormals(Mesh: spher.Out)": "2:32: spher is not declared",
		"m := primitives.UvSphere(Radius: dims.X)":                                   "1:34: dims is not declared",
		"x := foo.Bar": "1:6: foo is not declared",
		"m := gltf.Material(AlphaMode: gltf.AlphaMode.Bogus)":                                                                                         "1:46: enum gltf.AlphaMode has no member Bogus; it has OPAQUE, MASK, BLEND",
		"enum E { A }\ns := Variable(Name: \"S\", Value: E.A)\np := Profile(Name: \"P\", Values: {s: E.B})":                                           "3:39: enum E has no member B; it has A",
		"enum E { A }\ns := Variable(Name: \"S\", Value: E.A)\nv := VariantSet(Name: \"V\", Dimensions: [Discrete(Variable: s, Values: [E.A, E.B])])": "3:79: enum E has no member B; it has A",
		"enum E { A }\ngraph G(S E = E.B) (Out E) {\n\tOut = S\n}":                                                                                    "2:17: enum E has no member B; it has A",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, compileErrors(t, src), want)
		})
	}
}

func TestImportedConstantsBuiltFromConstantsAreShared(t *testing.T) {
	opts := files(map[string][]byte{
		"lib.pf": []byte("half := base / 2.0\nbase := 4.0\nskipped := primitives.Cube(Width: half)\ngraph Half() (Out float64) {\n\tOut = half\n}\n"),
	})
	src := `import "lib.pf"
h := Half()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: h + half))]))
`
	result, err := compileWith(t, src, opts)
	require.NoError(t, err)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0].String(), "lib.pf:3:1: skipped is ignored")

	instance, _, err := lang.Build(src, config(), opts)
	require.NoError(t, err)
	assert.Equal(t, 2.0, evaluate(t, instance, "h", "Out"))
}

func TestFilesThatImportEachOtherCompile(t *testing.T) {
	src := `import "./lib.pf"
graph Twice(X float64) (Out float64) {
	Out = Double(X: X)
}
t := Twice(X: 2.0)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: t))]))
`
	opts := files(map[string][]byte{
		"main.pf": []byte(src),
		"lib.pf":  []byte("import \"./main.pf\"\ngraph Double(X float64) (Out float64) {\n\tOut = X * 2.0\n}\n"),
	})
	instance, warnings, err := lang.Build(src, config(), opts)
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 4.0, evaluate(t, instance, "t", "Out"))
}

func TestEnumMembersMustFitTheirPort(t *testing.T) {
	tests := map[string]string{
		"m := gltf.Material(AlphaMode: gltf.LightType.Spot)":                                                                  "gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"m := gltf.Material(AlphaMode: LightType.Spot)":                                                                       "gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not LightType",
		"enum E { A }\nm := gltf.Material(AlphaMode: E.A)":                                                                    "gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not E",
		"mode := gltf.LightType.Spot\nm := gltf.Material(AlphaMode: mode)":                                                    "2:31: gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"enum E { A }\nmode := E.A\nm := gltf.Material(AlphaMode: mode)":                                                      "3:31: gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not E",
		"s := Variable(Name: \"S\", Value: gltf.LightType.Spot)\nm := gltf.Material(AlphaMode: s)":                            "2:31: gltf.Material.AlphaMode (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"mode := gltf.AlphaMode.OPAQUE\nm := gltf.Material(MetallicFactor: mode)":                                             "2:36: gltf.Material.MetallicFactor (norm.UFloat64) takes no enum member",
		"m := gltf.Material(MetallicFactor: gltf.AlphaMode.OPAQUE)":                                                           "gltf.Material.MetallicFactor (norm.UFloat64) takes no enum member",
		"graph G(S gltf.AlphaMode = gltf.LightType.Spot) (Out gltf.AlphaMode) {\n\tOut = S\n}":                                "default for S (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"s := Variable(Name: \"S\", Value: gltf.AlphaMode.MASK)\np := Profile(Name: \"P\", Values: {s: gltf.LightType.Spot})": "s (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"enum E { A }\nenum F { A }\ngraph G(S E) (Out E) {\n\tOut = S\n}\nf := F.A\ng := G(S: f)":                            "7:11: G.S (enum/E) needs a E member, not F",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, strings.Join(compileErrors(t, src), "\n"), want)
		})
	}
}

func TestListsHoldMembersOfOneEnum(t *testing.T) {
	tests := map[string]string{
		"modes := [AlphaMode.Mask, LightType.Spot]":                                                           "1:37: list item 1 (gltf.AlphaMode) needs a gltf.AlphaMode member, not LightType",
		"modes := [gltf.AlphaMode.MASK, gltf.LightType.Spot]\nm := gltf.Material(AlphaMode: modes[0])":        "1:47: list item 1 (gltf.AlphaMode) needs a gltf.AlphaMode member, not gltf.LightType",
		"enum E { A }\nenum F { B }\nmixed := [E.A, F.B]":                                                     "3:18: list item 1 (E) needs a E member, not F",
		"enum E { A }\nmixed := [1, E.A]":                                                                     "2:11: list item 0 (E) takes no literal of this kind",
		"enum E { A }\nenum F { B }\ngraph G(S []E) (Out []E) {\n\tOut = S\n}\ng := G(S: [E.A, F.B])":         "6:19: list item 1 (E) needs a E member, not F",
		"enum E { A }\nenum F { B }\ne := E.A\ngraph G(S []E) (Out []E) {\n\tOut = S\n}\ng := G(S: [e, F.B])": "7:17: list item 1 (E) needs a E member, not F",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, strings.Join(compileErrors(t, src), "\n"), want)
		})
	}

	src := `
enum Style { Flat, Round }
styles := [Style.Flat, Style.Round]
modes := [gltf.AlphaMode.MASK, gltf.AlphaMode.BLEND]
graph Pick(S Style) (Out float64) {
	Out = S == Style.Round ? 2.0 : 1.0
}
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [
	gltf.Model(Mesh: primitives.Cube(Width: Pick(S: styles[1])), Material: gltf.Material(AlphaMode: modes[0])),
]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	writeGLB(t, instance, "x")
}

func TestEnumMembersReachTheirOwnPorts(t *testing.T) {
	src := `
enum Style { Flat, Round }
graph Pick(S Style = Style.Round, Mode gltf.AlphaMode = AlphaMode.Mask) (Out gltf.AlphaMode) {
	Out = S == Style.Round ? Mode : gltf.AlphaMode.OPAQUE
}
blend := AlphaMode.Blend
shared := gltf.AlphaMode.MASK
a := gltf.Material(AlphaMode: blend)
b := gltf.Material(AlphaMode: Pick(Mode: shared))
c := gltf.Material(AlphaMode: gltf.AlphaMode.Mask)
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [
	gltf.Model(Mesh: primitives.Cube(), Material: a),
	gltf.Model(Mesh: primitives.Cube(), Material: b),
	gltf.Model(Mesh: primitives.Cube(), Material: c),
]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	writeGLB(t, instance, "x")
}

func TestParameterDefaultsTakeDerivedConstants(t *testing.T) {
	src := `
width := 2.0
half := width / 2.0
sizes := [half, width]
graph Scaled(By float64 = half, All []float64 = sizes) (Out float64, Sizes []float64) {
	width := By * 10.0
	half := width + 1.0
	Out = half
	Sizes = All
}
s := Scaled()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.Cube(Width: s.Out, Height: max(s.Sizes)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Equal(t, 11.0, evaluate(t, instance, "s", "Out"))
	assert.Equal(t, []float64{1, 2}, evaluate(t, instance, "s", "Sizes"))

	assert.Contains(t, compileErrors(t, "c := primitives.Cube()\ngraph G(M modeling.Mesh = c) (Out modeling.Mesh) {\n\tOut = M\n}"),
		"2:27: the default for M must be a constant, and c is not one")
}

func TestEmptyListConstantsTakeTheirTypeFromAResult(t *testing.T) {
	src := `
shared := []
graph Local() (Out []float64) {
	empty := []
	Out = empty
}
graph Shared() (Out []int) {
	Out = shared
}
l := Local()
s := Shared()
out := Producer(Name: "x", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: primitives.UvSphere(Radius: max(l), Rows: max(s)))]))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)
	assert.Empty(t, evaluate(t, instance, "l", "Out"))
	assert.IsType(t, []int{}, evaluate(t, instance, "s", "Out"))
}

func TestDeclarationsNeedAName(t *testing.T) {
	tests := map[string]string{
		"r := Variable(Name: \"\", Value: 1.0)":         "1:21: Variable needs a non-empty Name",
		"g := VariableGroup(Name: \"\", Variables: [])": "1:26: VariableGroup needs a non-empty Name",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Contains(t, compileErrors(t, src), want)
		})
	}
}
