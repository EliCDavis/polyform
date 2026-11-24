package mcp_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	polyformmcp "github.com/EliCDavis/polyform/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const ballSource = `// Name: Ball

radius := Variable(Name: "Radius", Value: 1.5)

graph Ball(Radius float64) (Out gltf.PolyformModel) {
	Out = gltf.Model(Mesh: primitives.UvSphere(Radius: Radius), Material: gltf.Material(Color: #ff8800))
}

ball := Ball(Radius: radius)
manifest := gltf.Manifest(Models: [ball])
out := Producer(Name: "ball", Manifest: manifest)
`

func TestBuildSourceReplacesGraphAndRenders(t *testing.T) {
	session, inst := testSessionWithInstance(t)
	path := filepath.Join(t.TempDir(), "ball.pf")
	require.NoError(t, os.WriteFile(path, []byte(ballSource), 0o644))

	var built struct {
		Nodes     int      `json:"nodes"`
		Subgraphs []string `json:"subgraphs"`
		Producers []string `json:"producers"`
	}
	callTool(t, session, "build_source", map[string]any{"path": path}, &built)
	assert.Equal(t, []string{"Ball"}, built.Subgraphs)
	assert.Equal(t, []string{"ball"}, built.Producers)
	assert.Equal(t, "Ball", inst.Details().Name)
	assert.True(t, inst.HasNodeWithId("ball"))

	var render struct {
		Path string `json:"path"`
	}
	out := filepath.Join(t.TempDir(), "ball.png")
	callTool(t, session, "render_preview", map[string]any{"nodeId": "manifest", "outputPath": out}, &render)
	info, err := os.Stat(out)
	require.NoError(t, err)
	assert.Greater(t, info.Size(), int64(0))

	edited := ballSource + "\nunused := primitives.UvSphere()\n"
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o644))
	var rebuilt struct {
		Warnings []string `json:"warnings"`
	}
	callTool(t, session, "build_source", map[string]any{"path": path}, &rebuilt)
	assert.Equal(t, []string{"ball.pf:13:1: unused feeds no producer, so no node was created for it\n\tunused := primitives.UvSphere()\n\t^"}, rebuilt.Warnings)
}

func TestBuildSourceKeepsTheOutline(t *testing.T) {
	session, _ := testSessionWithInstance(t)
	path := filepath.Join(t.TempDir(), "ball.pf")
	require.NoError(t, os.WriteFile(path, []byte(ballSource), 0o644))
	callTool(t, session, "build_source", map[string]any{"path": path}, nil)
	callTool(t, session, "set_outline", map[string]any{"yaml": dogOutline}, nil)

	callTool(t, session, "build_source", map[string]any{"path": path}, nil)
	var got struct {
		Yaml string `json:"yaml"`
	}
	callTool(t, session, "get_outline", map[string]any{}, &got)
	assert.Equal(t, dogOutline, got.Yaml)
}

func TestCheckOutlineDoesNotCountNodesInASourceBuild(t *testing.T) {
	session, inst := testSessionWithInstance(t)
	width := "X"
	for range 70 {
		width = "(" + width + " + 1.0)"
	}
	src := "graph Big(X float64 = 1.0) (Out gltf.PolyformModel) {\n\tOut = gltf.Model(Mesh: primitives.Cube(Width: " + width + "))\n}\n\n" +
		"big := Big()\nout := Producer(Name: \"big\", Manifest: gltf.Manifest(Models: [big]))\n"
	path := filepath.Join(t.TempDir(), "big.pf")
	require.NoError(t, os.WriteFile(path, []byte(src), 0o644))
	callTool(t, session, "build_source", map[string]any{"path": path}, nil)
	var set struct {
		Accepted bool  `json:"accepted"`
		Issues   []any `json:"issues"`
	}
	callTool(t, session, "set_outline", map[string]any{"yaml": `
version: 1
subject: thing
style: mechanical
extent: 1.0
parts:
  thing:
    material: stone
    children:
      Big: { count: 1, size: 0.6 }
      base: { count: 1, size: 0.4, thickness: 1.0, primitive: primitives.Cube }
  Big:
    children:
      box: { count: 1, size: 0.6, thickness: 1.0, primitive: primitives.Cube }
      lid: { count: 1, size: 0.4, thickness: 1.0, primitive: primitives.Cube }
`}, &set)
	require.True(t, set.Accepted, "%v", set.Issues)

	check := func() []string {
		var out struct {
			Findings []struct {
				Kind string `json:"kind"`
			} `json:"findings"`
		}
		callTool(t, session, "check_outline", map[string]any{}, &out)
		var kinds []string
		for _, f := range out.Findings {
			kinds = append(kinds, f.Kind)
		}
		return kinds
	}
	assert.NotContains(t, check(), "oversized-leaf")

	inst.SetMetadata("source", nil)
	assert.Contains(t, check(), "oversized-leaf")
}

func TestBuildSourceReportsErrorsAndKeepsGraph(t *testing.T) {
	session, inst := testSessionWithInstance(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.pf")
	require.NoError(t, os.WriteFile(good, []byte(ballSource), 0o644))
	callTool(t, session, "build_source", map[string]any{"path": good}, nil)

	bad := filepath.Join(dir, "bad.pf")
	require.NoError(t, os.WriteFile(bad, []byte("x := primitives.UvSphere(Radiu: 1)\ny := a(1)\n"), 0o644))
	msg := callToolExpectingError(t, session, "build_source", map[string]any{"path": bad})
	assert.Contains(t, msg, "bad.pf:2:8: arguments are named, as Port: value; found '1'\n\ty := a(1)\n\t       ^")
	assert.True(t, inst.HasNodeWithId("ball"), "a file that fails leaves the previous graph in place")

	require.NoError(t, os.WriteFile(bad, []byte("x := primitives.UvSphere(Radiu: 1)\n"), 0o644))
	msg = callToolExpectingError(t, session, "build_source", map[string]any{"path": bad})
	assert.Contains(t, msg, "bad.pf:1:26: primitives.UvSphere has no input Radiu")
}

func TestSourceReferenceDescribesTheLanguage(t *testing.T) {
	session := testSession(t)
	var out struct {
		Reference string `json:"reference"`
	}
	callTool(t, session, "source_reference", map[string]any{}, &out)
	assert.Contains(t, out.Reference, "build_source")
	assert.Contains(t, out.Reference, "foreach")
}

func TestSourceSignatures(t *testing.T) {
	session := testSession(t)
	var out struct {
		Signatures []string `json:"signatures"`
	}
	callTool(t, session, "source_signatures", map[string]any{"names": []string{"primitives.UvSphere", "gltf.Manifest", "primitives.Cylinder"}}, &out)
	require.Len(t, out.Signatures, 3)
	assert.Contains(t, out.Signatures[0], "primitives.UvSphere(")
	assert.Contains(t, out.Signatures[0], "Columns int")
	assert.Contains(t, out.Signatures[0], "(Out modeling.Mesh)")
	assert.Contains(t, out.Signatures[1], "Models [...]gltf.PolyformModel")
	assert.Contains(t, out.Signatures[2], "\tRadius2 float64, // Radius at the top (+Y) end")

	msg := callToolExpectingError(t, session, "source_signatures", map[string]any{"names": []string{"primitives.UvSpher"}})
	assert.Contains(t, msg, "did you mean primitives.UvSphere")
}

func TestSourceSignaturesSearchesByWhatANodeDoes(t *testing.T) {
	session := testSession(t)
	var out polyformmcp.SourceSignaturesOutput
	callTool(t, session, "source_signatures", map[string]any{"query": "vector length"}, &out)
	assert.Contains(t, strings.Join(out.Matches, "\n"), "vector3.Length[float64]")

	msg := callToolExpectingError(t, session, "source_signatures", map[string]any{"names": []string{"math.Remainder"}})
	assert.Contains(t, msg, "math.Modulo[float64]")
}
