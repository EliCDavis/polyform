package graph_test

import (
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/subgraph"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nestedPlacement struct {
	outer  *graph.SubgraphInstanceNode
	nested string
	breaks *bool
}

// The outer subgraph passes In through to Out, and places another that nothing reads.
func placeNested(t *testing.T, each bool) nestedPlacement {
	t.Helper()
	const fragileType = "Fragile"
	broken := false
	factory := &refutil.TypeFactory{}
	refutil.RegisterType[nodes.Struct[floatPairSourceNode]](factory)
	refutil.RegisterType[nodes.Struct[floatSourceNode]](factory)
	factory.RegisterBuilder(subgraph.InputNodeTypeKey, func() any { return subgraph.NewInputNode("", "") })
	factory.RegisterBuilder(subgraph.OutputNodeTypeKey, func() any { return subgraph.NewOutputNode("", "") })
	factory.RegisterBuilder(fragileType, func() any {
		if broken {
			return "not a node"
		}
		return &nodes.Struct[floatConsumerNode]{}
	})
	root := graph.New(graph.Config{TypeFactory: factory})
	nodes.DiscoverPortTypes(factory)

	require.NoError(t, root.CreateSubGraph("nested", "nested", ""))
	nested, err := root.SubGraphInstance("nested")
	require.NoError(t, err)
	_, _, err = nested.CreateNode(fragileType)
	require.NoError(t, err)
	nestedType, err := root.RegisterSubGraphNodeType("nested")
	require.NoError(t, err)

	require.NoError(t, root.CreateSubGraph("outer", "outer", ""))
	outer, err := root.SubGraphInstance("outer")
	require.NoError(t, err)
	_, nestedID, err := outer.CreateNode(nestedType)
	require.NoError(t, err)
	in := boundary(t, outer, subgraph.InputNodeTypeKey, "float64", "In")
	out := boundary(t, outer, subgraph.OutputNodeTypeKey, "float64", "Out")
	require.NoError(t, outer.ConnectNodes(in, subgraph.ValuePortName, out, subgraph.ValuePortName))
	outerType, err := root.RegisterSubGraphNodeType("outer")
	require.NoError(t, err)

	placed, placedID, err := root.CreateNode(outerType)
	require.NoError(t, err)
	sourceType := floatSourceType
	if each {
		require.NoError(t, errOf(root.SetForEach(placedID, true)))
		sourceType = floatPairSourceType
	}
	_, source, err := root.CreateNode(sourceType)
	require.NoError(t, err)
	require.NoError(t, root.ConnectNodes(source, "Out", placedID, "In"))
	return nestedPlacement{outer: placed.(*graph.SubgraphInstanceNode), nested: nestedID, breaks: &broken}
}

func (p nestedPlacement) copyIn(outer *graph.Graph) *graph.Graph {
	return outer.Node(p.nested).(*graph.SubgraphInstanceNode).BuiltGraph()
}

func TestBuildingAPlacementBuildsThePlacementsInsideIt(t *testing.T) {
	p := placeNested(t, false)

	live, err := p.outer.Live()
	require.NoError(t, err)

	assert.NotNil(t, p.copyIn(live))
}

func TestBuildingForEachRunsBuildsThePlacementsInsideThem(t *testing.T) {
	p := placeNested(t, true)

	runs, err := p.outer.Runs()
	require.NoError(t, err)

	require.Len(t, runs, 2)
	for _, run := range runs {
		assert.NotNil(t, p.copyIn(run))
	}
}

func TestABrokenPlacementNothingReadsDoesNotBreakTheOneAroundIt(t *testing.T) {
	p := placeNested(t, false)
	*p.breaks = true

	live, err := p.outer.Live()
	require.NoError(t, err)

	_, err = live.Node(p.nested).(*graph.SubgraphInstanceNode).Live()
	assert.ErrorContains(t, err, "did not create a node")
}
