package mcp_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderImages(t *testing.T, session *mcpsdk.ClientSession, args map[string]any) []*mcpsdk.ImageContent {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "render_preview", Arguments: args})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotNil(t, res.StructuredContent)
	var images []*mcpsdk.ImageContent
	for _, c := range res.Content {
		if img, ok := c.(*mcpsdk.ImageContent); ok {
			images = append(images, img)
		}
	}
	return images
}

func TestRenderPreviewReturnsTheImage(t *testing.T) {
	session := testSession(t)
	model := makeCubeModel(t, session, "cube", 1, 1, 1, 0, 0)
	path := filepath.Join(t.TempDir(), "cube.png")

	images := renderImages(t, session, map[string]any{"nodeId": model, "outputPath": path, "width": 64, "height": 48})
	require.Len(t, images, 1)
	assert.Equal(t, "image/png", images[0].MIMEType)
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(written, images[0].Data))

	assert.Empty(t, renderImages(t, session, map[string]any{"nodeId": model, "outputPath": path, "width": 64, "height": 48, "skipImage": true}))
}
