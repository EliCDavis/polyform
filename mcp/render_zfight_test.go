package mcp_test

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	polyformmcp "github.com/EliCDavis/polyform/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeBoxModel(t *testing.T, session *mcpsdk.ClientSession, name, w, h, d, y string) string {
	t.Helper()
	var cube polyformmcp.CreateNodeOutput
	callTool(t, session, "create_node", map[string]any{
		"type": cubeNodeType,
		"inputs": map[string]any{
			"Width": map[string]any{"value": w}, "Height": map[string]any{"value": h}, "Depth": map[string]any{"value": d},
		},
	}, &cube)
	var model polyformmcp.CreateNodeOutput
	callTool(t, session, "create_node", map[string]any{
		"type": gltfModelType,
		"inputs": map[string]any{
			"Name":        map[string]any{"value": `"` + name + `"`},
			"Mesh":        map[string]any{"nodeId": cube.NodeId, "port": "Out"},
			"Translation": map[string]any{"value": `{"x":0,"y":` + y + `,"z":0}`},
		},
	}, &model)
	return model.NodeId
}

func renderPair(t *testing.T, session *mcpsdk.ClientSession, a, b string, extra map[string]any) (polyformmcp.RenderPreviewOutput, image.Image) {
	t.Helper()
	var manifest polyformmcp.CreateNodeOutput
	callTool(t, session, "create_node", map[string]any{
		"type": gltfManifestType,
		"inputs": map[string]any{"Models": map[string]any{"elements": []any{
			map[string]any{"nodeId": a, "port": "Out"},
			map[string]any{"nodeId": b, "port": "Out"},
		}}},
	}, &manifest)

	path := filepath.Join(t.TempDir(), "zfight.png")
	args := map[string]any{
		"nodeId": manifest.NodeId, "outputPath": path,
		"views": []map[string]any{{"azimuth": 20, "elevation": 60}},
	}
	for k, v := range extra {
		args[k] = v
	}
	var out polyformmcp.RenderPreviewOutput
	callTool(t, session, "render_preview", args, &out)

	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	img, _, err := image.Decode(f)
	require.NoError(t, err)
	return out, img
}

func TestRenderPreviewReportsCoplanarPartsAsZFighting(t *testing.T) {
	session := testSession(t)
	slab := makeBoxModel(t, session, "Slab", "4", "1", "4", "0")
	plate := makeBoxModel(t, session, "Plate", "2", "1", "2", "0")

	out, _ := renderPair(t, session, slab, plate, nil)

	require.Len(t, out.ZFighting, 1)
	fight := out.ZFighting[0]
	assert.ElementsMatch(t, []string{"Slab", "Plate"}, []string{fight.A, fight.B})
	assert.Greater(t, fight.Pixels, 1000)
	assert.NotEmpty(t, out.Warnings)
}

func TestRenderPreviewDoesNotReportSeparatedLayersAsZFighting(t *testing.T) {
	session := testSession(t)
	slab := makeBoxModel(t, session, "Slab", "4", "1", "4", "0")
	plate := makeBoxModel(t, session, "Plate", "2", "1", "2", "0.05")

	out, _ := renderPair(t, session, slab, plate, nil)

	assert.Empty(t, out.ZFighting)
}

func TestRenderPreviewDoesNotReportCrossingPartsAsZFighting(t *testing.T) {
	session := testSession(t)
	slab := makeBoxModel(t, session, "Slab", "4", "1", "4", "0")
	post := makeBoxModel(t, session, "Post", "0.5", "3", "0.5", "0.5")

	out, _ := renderPair(t, session, slab, post, nil)

	assert.Empty(t, out.ZFighting)
}

func TestRenderPreviewPaintsZFightingWhenAsked(t *testing.T) {
	magenta := func(img image.Image) int {
		count := 0
		bounds := img.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r > 60000 && g < 5000 && b > 60000 {
					count++
				}
			}
		}
		return count
	}

	session := testSession(t)
	slab := makeBoxModel(t, session, "Slab", "4", "1", "4", "0")
	plate := makeBoxModel(t, session, "Plate", "2", "1", "2", "0")

	_, plain := renderPair(t, session, slab, plate, nil)
	_, painted := renderPair(t, session, slab, plate, map[string]any{"showZFighting": true})

	assert.Zero(t, magenta(plain))
	assert.Greater(t, magenta(painted), 500)
}
