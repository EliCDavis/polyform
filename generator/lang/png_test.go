package lang_test

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/EliCDavis/polyform/drawing/coloring"
	_ "github.com/EliCDavis/polyform/drawing/texturing"
)

func TestProceduralTextureWritesAPNG(t *testing.T) {
	src := `
grain := texturing.ApplyGradient[coloring.Color](
	Time: texturing.Noise(Width: 32, Height: 16).Perlin,
	Gradient: coloring.GradientColor(In: [coloring.GradientKey[coloring.Color](Time: 0.0, Value: #f2e2c4), coloring.GradientKey[coloring.Color](Time: 1.0, Value: #6e4a2e)]),
)
wood := Producer(Name: "wood.png", Manifest: texturing.PNG(Texture: grain, Name: "wood.png"))
`
	instance, warnings, err := lang.Build(src, config())
	require.NoError(t, err)
	assert.Empty(t, warnings)

	manifest, err := instance.Manifest("wood.png")
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, manifest.Entries[manifest.Main].Artifact.Write(&buf))
	img, err := png.Decode(&buf)
	require.NoError(t, err)
	assert.Equal(t, 32, img.Bounds().Dx())
	assert.Equal(t, 16, img.Bounds().Dy())
}
