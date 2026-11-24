package lang_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func glb(t *testing.T, instance *graph.Instance, producer string) []byte {
	t.Helper()
	manifest, err := instance.Manifest(producer)
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, manifest.Entries[manifest.Main].Artifact.Write(&buf))
	return buf.Bytes()
}

func TestDiscoSourceMatchesDiscoExample(t *testing.T) {
	saved, err := os.ReadFile(filepath.Join("..", "edit", "examples", "disco.json"))
	require.NoError(t, err)
	original := graph.New(config())
	require.NoError(t, original.ApplyAppSchema(saved))

	src, err := os.ReadFile(filepath.Join("testdata", "disco.pf"))
	require.NoError(t, err)
	built, warnings, err := lang.Build(string(src), config())
	require.NoError(t, err)
	assert.Empty(t, warnings)

	want := glb(t, original, "disco.glb")
	got := glb(t, built, "disco.glb")
	if out := os.Getenv("DISCO_OUT"); out != "" {
		require.NoError(t, os.WriteFile(filepath.Join(out, "disco-json.glb"), want, 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(out, "disco-pf.glb"), got, 0o644))
	}
	assert.Equal(t, len(want), len(got))
	assert.True(t, bytes.Equal(want, got), "the .pf build writes a different glb")
}
