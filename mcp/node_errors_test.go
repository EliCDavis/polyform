package mcp_test

import (
	"os"
	"path/filepath"
	"testing"

	polyformmcp "github.com/EliCDavis/polyform/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	csgSubtractType = "github.com/EliCDavis/polyform/nodes.Struct[github.com/EliCDavis/polyform/modeling/csg.SubtractNode]"
	quadNodeType    = "github.com/EliCDavis/polyform/nodes.Struct[github.com/EliCDavis/polyform/modeling/primitives.QuadNode]"
)

func TestInspectionToolsReportAFailedNodeInsideASubgraph(t *testing.T) {
	session := testSession(t)
	callTool(t, session, "create_subgraph", map[string]any{
		"id": "drilled", "name": "Drilled",
		"nodes": []map[string]any{
			{"alias": "sheet", "type": quadNodeType, "inputs": map[string]any{
				"Width": map[string]any{"value": "2"}, "Depth": map[string]any{"value": "2"},
			}},
			{"alias": "bit", "type": sphereNodeType, "inputs": map[string]any{"Radius": map[string]any{"value": "0.6"}}},
			{"alias": "cut", "type": csgSubtractType, "inputs": map[string]any{
				"Base":   map[string]any{"nodeId": "sheet", "port": "Out"},
				"Remove": map[string]any{"elements": []map[string]any{{"nodeId": "bit", "port": "Out"}}},
			}},
		},
		"outputs": []map[string]any{{"name": "Mesh", "nodeId": "cut", "port": "Out"}},
	}, &polyformmcp.CreateSubgraphOutput{})

	var placed polyformmcp.InstantiateSubgraphOutput
	callTool(t, session, "instantiate_subgraph", map[string]any{"subgraphId": "drilled"}, &placed)

	var mesh polyformmcp.DescribeMeshOutput
	callTool(t, session, "describe_mesh", map[string]any{"nodeId": placed.NodeId, "port": "Mesh"}, &mesh)
	assert.Zero(t, mesh.Triangles)
	require.Len(t, mesh.NodeErrors, 1, "%+v", mesh.NodeErrors)
	assert.Equal(t, placed.NodeId+"/", mesh.NodeErrors[0].Path[:len(placed.NodeId)+1])
	assert.Equal(t, "modeling/csg.SubtractNode", mesh.NodeErrors[0].Type)
	assert.Contains(t, mesh.NodeErrors[0].Error, "Base")

	var value polyformmcp.EvaluateNodeOutput
	callTool(t, session, "evaluate_node", map[string]any{"nodeId": placed.NodeId, "port": "Mesh"}, &value)
	assert.Equal(t, mesh.NodeErrors, value.NodeErrors)
}

func TestRenderPreviewReportsErrorsFromAViewsOwnVariables(t *testing.T) {
	session, _ := testSessionWithInstance(t)
	path := filepath.Join(t.TempDir(), "sign.pf")
	require.NoError(t, os.WriteFile(path, []byte(`
height := Variable(Name: "Height", Value: 1.0)
graph Sign(Height float64) (Out gltf.PolyformModel) {
	Out = gltf.Model(Mesh: extrude.Text(Text: "A", Height: Height, Depth: 0.1).Z)
}
manifest := gltf.Manifest(Models: [Sign(Height: height), gltf.Model(Mesh: primitives.Cube())])
out := Producer(Name: "sign", Manifest: manifest)
`), 0o644))
	callTool(t, session, "build_source", map[string]any{"path": path}, nil)

	var render polyformmcp.RenderPreviewOutput
	callTool(t, session, "render_preview", map[string]any{
		"nodeId":     "manifest",
		"outputPath": filepath.Join(t.TempDir(), "sign.png"),
		"views": []any{
			map[string]any{"name": "normal"},
			map[string]any{"name": "flat", "variables": map[string]any{"Height": "0"}},
			map[string]any{"name": "after"},
		},
	}, &render)

	require.Len(t, render.NodeErrors, 1, "%+v", render.NodeErrors)
	assert.Contains(t, render.NodeErrors[0].Error, "height must be positive")
	assert.Contains(t, render.NodeErrors[0].View, "flat")
}

func TestInspectionToolsReportNothingForAHealthyGraph(t *testing.T) {
	session := testSession(t)
	var created polyformmcp.CreateNodeOutput
	callTool(t, session, "create_node", map[string]any{"type": sphereNodeType}, &created)

	var mesh polyformmcp.DescribeMeshOutput
	callTool(t, session, "describe_mesh", map[string]any{"nodeId": created.NodeId}, &mesh)
	assert.NotZero(t, mesh.Triangles)
	assert.Empty(t, mesh.NodeErrors)
}
