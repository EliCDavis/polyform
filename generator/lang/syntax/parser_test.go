package syntax_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dump(e syntax.Expression) string {
	switch v := e.(type) {
	case *syntax.Identifier:
		return v.Name
	case *syntax.Selector:
		return dump(v.Target) + "." + v.Field
	case *syntax.IntLiteral:
		return fmt.Sprintf("%d", v.Value)
	case *syntax.FloatLiteral:
		return fmt.Sprintf("%gf", v.Value)
	case *syntax.StringLiteral:
		return fmt.Sprintf("%q", v.Value)
	case *syntax.ColorLiteral:
		return "#" + v.Hex
	case *syntax.BoolLiteral:
		return fmt.Sprint(v.Value)
	case *syntax.Unary:
		return fmt.Sprintf("(%s %s)", v.Operator, dump(v.Operand))
	case *syntax.Binary:
		return fmt.Sprintf("(%s %s %s)", dump(v.Left), v.Operator, dump(v.Right))
	case *syntax.Tuple:
		return "(" + dumpList(v.Elements) + ")"
	case *syntax.List:
		return "[" + dumpList(v.Elements) + "]"
	case *syntax.Map:
		parts := make([]string, len(v.Entries))
		for i, entry := range v.Entries {
			parts[i] = entry.Key + ": " + dump(entry.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *syntax.Call:
		var b strings.Builder
		if v.ForEach {
			b.WriteString("foreach ")
		}
		b.WriteString(dump(v.Function))
		if len(v.TypeArguments) > 0 {
			args := make([]string, len(v.TypeArguments))
			for i, t := range v.TypeArguments {
				args[i] = t.String()
			}
			b.WriteString("[" + strings.Join(args, ", ") + "]")
		}
		parts := make([]string, len(v.Arguments))
		for i, a := range v.Arguments {
			parts[i] = a.Name + ": " + dump(a.Value)
		}
		b.WriteString("(" + strings.Join(parts, ", ") + ")")
		return b.String()
	}
	return fmt.Sprintf("<%T>", e)
}

func dumpList(elems []syntax.Expression) string {
	parts := make([]string, len(elems))
	for i, e := range elems {
		parts[i] = dump(e)
	}
	return strings.Join(parts, ", ")
}

func parseValue(t *testing.T, src string) string {
	t.Helper()
	file, err := syntax.Parse("x := " + src)
	require.NoError(t, err)
	require.Len(t, file.Declarations, 1)
	return dump(file.Declarations[0].(*syntax.Binding).Value)
}

func parseErrors(t *testing.T, src string) syntax.Diagnostics {
	t.Helper()
	_, err := syntax.Parse(src)
	require.Error(t, err)
	list, ok := err.(syntax.Diagnostics)
	require.True(t, ok)
	return list
}

const discoBall = `// Name: Disco Ball
// Version: 0.1.0

import "./eye.pf"

attachmentColor := Variable(
	Name: "Attachment Color",
	Description: "Color of the apparatus",
	Value: #4b4848,
)

radius := 1.0

// A faceted ball.
graph DiscoBall(Radius float64 = 1.0, Mat gltf.PolyformMaterial) (Out gltf.PolyformModel) {
	flattened := meshops.FlatNormals(
		Mesh: primitives.UvSphere(Radius: Radius * 2).Out,
	)
	Out = gltf.Model(Mesh: flattened.Out, Material: Mat).Out
}

discoMat := gltf.Material(Color: attachmentColor, Roughness: 0)

//pf:embed textures/brick.png
brick := parameter.Image()

disco := DiscoBall(Radius: radius, Mat: discoMat)
`

func TestParseDiscoBall(t *testing.T) {
	file, err := syntax.Parse(discoBall)
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"Name": "Disco Ball", "Version": "0.1.0"}, file.Header)
	assert.Equal(t, []syntax.Import{{Position: syntax.Position{Line: 4, Column: 1}, Path: "./eye.pf"}}, file.Imports)
	require.Len(t, file.Declarations, 6)

	color := file.Declarations[0].(*syntax.Binding)
	assert.Equal(t, "attachmentColor", color.Name)
	assert.Equal(t, `Variable(Name: "Attachment Color", Description: "Color of the apparatus", Value: #4b4848)`, dump(color.Value))

	assert.Equal(t, "1f", dump(file.Declarations[1].(*syntax.Binding).Value))

	g := file.Declarations[2].(*syntax.Graph)
	assert.Equal(t, "DiscoBall", g.Name)
	assert.Equal(t, "A faceted ball.", g.Description)
	assert.Equal(t, syntax.Position{Line: 15, Column: 1}, g.Position)
	require.Len(t, g.Parameters, 2)
	assert.Equal(t, "Radius", g.Parameters[0].Name)
	assert.Equal(t, "float64", g.Parameters[0].Type.String())
	assert.Equal(t, "1f", dump(g.Parameters[0].Default))
	assert.Equal(t, "gltf.PolyformMaterial", g.Parameters[1].Type.String())
	assert.Nil(t, g.Parameters[1].Default)
	require.Len(t, g.Results, 1)
	assert.Equal(t, "Out", g.Results[0].Name)

	require.Len(t, g.Body, 2)
	flattened := g.Body[0].(*syntax.Binding)
	assert.Equal(t, "meshops.FlatNormals(Mesh: primitives.UvSphere(Radius: (Radius * 2)).Out)", dump(flattened.Value))
	out := g.Body[1].(*syntax.Assign)
	assert.Equal(t, "Out", out.Name)
	assert.Equal(t, "gltf.Model(Mesh: flattened.Out, Material: Mat).Out", dump(out.Value))

	assert.Equal(t, "gltf.Material(Color: attachmentColor, Roughness: 0)", dump(file.Declarations[3].(*syntax.Binding).Value))

	brick := file.Declarations[4].(*syntax.Binding)
	assert.Equal(t, "textures/brick.png", brick.Embed)
	assert.Empty(t, brick.Description)

	assert.Equal(t, "DiscoBall(Radius: radius, Mat: discoMat)", dump(file.Declarations[5].(*syntax.Binding).Value))
}

func TestParseLiterals(t *testing.T) {
	tests := map[string]string{
		"1":                       "1",
		"-1":                      "-1",
		"1.5":                     "1.5f",
		"2e3":                     "2000f",
		`"hi\n"`:                  `"hi\n"`,
		"#4B4848ff":               "#4B4848ff",
		"(1, 2)":                  "(1, 2)",
		"(1, 2.0, 3)":             "(1, 2f, 3)",
		"(1, 2, 3, 4)":            "(1, 2, 3, 4)",
		"[1, 2, 3,]":              "[1, 2, 3]",
		"[]":                      "[]",
		"{radius: 0.5}":           "{radius: 0.5f}",
		"sdf.Union":               "sdf.Union",
		"Style.Round":             "Style.Round",
		"(a)":                     "a",
		"-a":                      "(- a)",
		"a + b * c":               "(a + (b * c))",
		"(a + b) * c":             "((a + b) * c)",
		"a - b - c":               "((a - b) - c)",
		"a / -2":                  "(a / -2)",
		"v.Out * 2":               "(v.Out * 2)",
		"Leg(Offset: o)":          "Leg(Offset: o)",
		"a || b && c > d + e * f": "(a || (b && (c > (d + (e * f)))))",
		"a <= b == c >= d":        "(((a <= b) == c) >= d)",
		"a < b != c":              "((a < b) != c)",
		"!a && b":                 "((! a) && b)",
		"!(a || b)":               "(! (a || b))",
		"a && b && c":             "((a && b) && c)",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Equal(t, want, parseValue(t, src))
		})
	}
}

func TestParseCalls(t *testing.T) {
	tests := map[string]string{
		"parameter.Value[float64](Value: 1)":                             "parameter.Value[float64](Value: 1)",
		"parameter.Value[vector3.Vector[float64]]()":                     "parameter.Value[vector3.Vector[float64]]()",
		"foreach Leg(Offset: offsets)":                                   "foreach Leg(Offset: offsets)",
		"Profile(Name: \"Small\", Values: {radius: 0.5}, Default: true)": "Profile(Name: \"Small\", Values: {radius: 0.5f}, Default: true)",
		"a(\n\tX: 1,\n\tY: 2\n)":                                         "a(X: 1, Y: 2)",
		"a(X: 1, // trailing\n Y: 2)":                                    "a(X: 1, Y: 2)",
		"a(X: b(Y: 1).Out)":                                              "a(X: b(Y: 1).Out)",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			assert.Equal(t, want, parseValue(t, src))
		})
	}
}

func TestParseGraphSignature(t *testing.T) {
	file, err := syntax.Parse(`graph Leg(Offset each vector3.Vector[float64], Lengths []float64) (Out gltf.PolyformModel, Tip vector3.Vector[float64]) {
}`)
	require.NoError(t, err)
	g := file.Declarations[0].(*syntax.Graph)
	require.Len(t, g.Parameters, 2)
	assert.True(t, g.Parameters[0].Each)
	assert.Equal(t, "vector3.Vector[float64]", g.Parameters[0].Type.String())
	assert.False(t, g.Parameters[1].Each)
	assert.Equal(t, "[]float64", g.Parameters[1].Type.String())
	require.Len(t, g.Results, 2)
	assert.Equal(t, "Tip", g.Results[1].Name)
	assert.Empty(t, g.Body)
}

func TestParseEnum(t *testing.T) {
	file, err := syntax.Parse("enum Style {\n\tRound,\n\tSquare,\n}\n")
	require.NoError(t, err)
	e := file.Declarations[0].(*syntax.Enum)
	assert.Equal(t, "Style", e.Name)
	assert.Equal(t, []string{"Round", "Square"}, e.Members)
}

func TestParseDocAndHeader(t *testing.T) {
	file, err := syntax.Parse("// Ball radius.\n// In meters.\nradius := 1\n\n// Not attached.\n\ncount := 2\n")
	require.NoError(t, err)
	assert.Nil(t, file.Header)
	assert.Equal(t, "Ball radius.\nIn meters.", file.Declarations[0].(*syntax.Binding).Description)
	assert.Empty(t, file.Declarations[1].(*syntax.Binding).Description)
}

func TestParseCRLF(t *testing.T) {
	file, err := syntax.Parse("// Name: A\r\n\r\nx := 1\r\ny := a(B: 2,\r\n C: 3)\r\n")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Name": "A"}, file.Header)
	assert.Len(t, file.Declarations, 2)
}

func TestParseErrors(t *testing.T) {
	tests := map[string]string{
		"x := a(1)":                      "1:8: arguments are named, as Port: value; found '1'",
		"x := a(B: 1 C: 2)":              "1:13: missing ',' before argument C",
		"x := a(B: 1, B: 2)":             "1:14: argument B is given twice",
		"x = 1":                          "1:1: '=' assigns a graph result and only belongs inside a graph body; declare x with ':='",
		"x := #12345":                    "1:6: color #12345 must be #rrggbb or #rrggbbaa",
		"x := (1, 2, 3, 4, 5)":           "1:6: a tuple has 2 to 4 elements, found 5",
		"x := 1 2":                       "1:8: expected end of line, found '2'",
		"x := foreach a":                 "1:6: foreach must be followed by a subgraph call",
		"x := \"open":                    "1:6: string is not closed with '\"'",
		"graph G() {\n\tgraph H() {}\n}": "2:2: graph declarations belong at the top level, not inside graph G",
		"graph G(A each []float64) {}":   "1:16: A: 'each' takes the element type, not a list",
		"graph max() {}":                 "1:7: max is a math function; pick another name for the graph",
		"x := a ? b":                     "1:11: expected ':' after the true branch of '?', found end of file",
		"x := a[]":                       "1:8: expected a value, found ']'",
		"graph G() (Out float64 = 1) {}": "1:24: results have no default values",
		"//pf:embed a.png\ngraph G() {}": "1:1: //pf:embed must sit directly above a binding",
		"//pf:embed a.png\n\nx := parameter.Image()":   "1:1: //pf:embed must sit directly above a binding",
		"x := 1\n//pf:embed a.png":                     "2:1: //pf:embed must sit directly above a binding",
		"graph G() {\n\tx := 1\n\t//pf:embed a.png\n}": "3:2: //pf:embed must sit directly above a binding",
		"//pf:bake a.png\nx := 1":                      "1:1: unknown directive //pf:bake",
		"enum E { A, A }":                              "1:13: enum E lists A twice",
		"x := {a: 1, a: 2}":                            "1:13: map key a is given twice",
		"x := a[]()":                                   "1:8: empty type argument list",
		"x := $":                                       "1:6: unexpected character '$'",
	}
	for src, want := range tests {
		t.Run(src, func(t *testing.T) {
			errs := parseErrors(t, src)
			assert.Equal(t, want, errs[0].String())
		})
	}
}

func TestParseRecoversAndReportsEveryBadDeclaration(t *testing.T) {
	errs := parseErrors(t, "a := b(1)\nc := 2\nd := e(F: 1 G: 2)\nh := 3\n")
	require.Len(t, errs, 2)
	assert.Equal(t, 1, errs[0].Position.Line)
	assert.Equal(t, 3, errs[1].Position.Line)
}
