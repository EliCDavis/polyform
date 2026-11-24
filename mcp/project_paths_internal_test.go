package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelativeGraphPathsResolveInTheProject(t *testing.T) {
	dir := t.TempDir()
	s := NewServer(graph.New(graph.Config{TypeFactory: registry.Types(), VariableFactory: NewTypedVariable}))
	s.projectDir = dir

	_, saved, err := s.saveGraph(context.Background(), nil, SaveGraphInput{Path: "saved.json"})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "saved.json"), saved.Path)
	assert.FileExists(t, filepath.Join(dir, "saved.json"))

	_, loaded, err := s.loadGraph(context.Background(), nil, LoadGraphInput{Path: "saved.json"})
	require.NoError(t, err)
	assert.True(t, loaded.Loaded)

	_, _, err = s.importSubgraphs(context.Background(), nil, ImportSubgraphsInput{Path: "saved.json"})
	require.NoError(t, err)

	_, err = os.Stat("saved.json")
	assert.True(t, os.IsNotExist(err))
}
