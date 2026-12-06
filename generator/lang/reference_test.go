package lang_test

import (
	"bytes"
	"image"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var pfBlock = regexp.MustCompile("(?s)```pf\r?\n(.*?)```")

func TestReferenceExamplesBuild(t *testing.T) {
	blocks := pfBlock.FindAllStringSubmatch(lang.Reference, -1)
	require.NotEmpty(t, blocks)

	var src strings.Builder
	for _, block := range blocks {
		src.WriteString(block[1])
		src.WriteString("\n")
	}

	var stone bytes.Buffer
	require.NoError(t, png.Encode(&stone, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	opts := files(map[string][]byte{
		"parts.pf":           []byte("graph Spare() (Out modeling.Mesh) {\n\tOut = primitives.Cube()\n}\n"),
		"textures/stone.png": stone.Bytes(),
	})

	instance, _, err := lang.Build(src.String(), config(), opts)
	require.NoError(t, err, src.String())
	assert.True(t, instance.HasNodeWithId("part"))
	assert.Contains(t, instance.ProducerNames(), "part")
}
