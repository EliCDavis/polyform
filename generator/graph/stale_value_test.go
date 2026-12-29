package graph_test

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/parameter"
	"github.com/EliCDavis/polyform/generator/subgraph"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/stretchr/testify/require"
)

type lazyPickNode struct{ Cond, A, B nodes.Output[float64] }

func (n lazyPickNode) Out(out *nodes.StructOutput[float64]) {
	if nodes.TryGetOutputValue(out, n.Cond, 0.) > 0 {
		out.Set(nodes.TryGetOutputValue(out, n.A, 0.))
		return
	}
	out.Set(nodes.TryGetOutputValue(out, n.B, 0.))
}

const lazyPickType = "github.com/EliCDavis/polyform/nodes.Struct[github.com/EliCDavis/polyform/generator/graph_test.lazyPickNode]"

func staleValueInstance() *graph.Instance {
	factory := &refutil.TypeFactory{}
	refutil.RegisterType[nodes.Struct[floatArraySourceNode]](factory)
	refutil.RegisterType[nodes.Struct[floatPairSourceNode]](factory)
	refutil.RegisterType[nodes.Struct[floatSingletonSourceNode]](factory)
	refutil.RegisterType[nodes.Struct[floatArraySumNode]](factory)
	refutil.RegisterType[nodes.Struct[liftedTotalNode]](factory)
	refutil.RegisterType[nodes.Struct[lazyPickNode]](factory)
	refutil.RegisterType[nodes.Struct[pickNode]](factory)
	factory.RegisterBuilder(subgraph.InputNodeTypeKey, func() any { return subgraph.NewInputNode("", "") })
	factory.RegisterBuilder(subgraph.OutputNodeTypeKey, func() any { return subgraph.NewOutputNode("", "") })
	factory.RegisterBuilder("Float64", func() any { return &parameter.Float64{} })
	instance := graph.New(graph.Config{TypeFactory: factory})
	nodes.DiscoverPortTypes(factory)
	return instance
}

type watchedPort struct{ node, port string }

func (w watchedPort) read(from *graph.Instance) string {
	for key, port := range from.Node(w.node).Outputs() {
		label := port.Name()
		if l, ok := port.(nodes.Labeled); ok {
			label = l.Label()
		}
		if key != w.port && label != w.port {
			continue
		}
		switch out := port.(type) {
		case nodes.Output[float64]:
			return fmt.Sprint(out.Value(), out.(nodes.Typed).Type())
		case nodes.Output[[]float64]:
			return fmt.Sprint(out.Value(), out.(nodes.Typed).Type())
		}
		return fmt.Sprintf("unreadable %T", port)
	}
	return "missing"
}

func (w watchedPort) glance(from *graph.Instance, r *rand.Rand) {
	for _, port := range from.Node(w.node).Outputs() {
		switch r.Intn(4) {
		case 0:
			port.(interface{ Version() int }).Version()
		case 1:
			port.(nodes.Typed).Type()
		case 2:
			if observable, ok := port.(nodes.ObservableExecution); ok {
				observable.ExecutionReport()
			}
		case 3:
			w.read(from)
		}
	}
}

type staleValueGraph struct {
	t       *testing.T
	root    *graph.Instance
	watched []watchedPort
	edits   []func(v int)
}

func (s *staleValueGraph) node(g *graph.Graph, key string) string {
	_, id, err := g.CreateNode(key)
	require.NoError(s.t, err)
	return id
}

func (s *staleValueGraph) wire(g *graph.Graph, from, fromPort, to, toPort string) {
	require.NoError(s.t, g.ConnectNodes(from, fromPort, to, toPort))
}

func (s *staleValueGraph) define(id string, fill func(g *graph.Graph)) (g *graph.Graph, typeKey string) {
	require.NoError(s.t, s.root.CreateSubGraph(id, id, ""))
	g, err := s.root.SubGraphInstance(id)
	require.NoError(s.t, err)
	fill(g)
	typeKey, err = s.root.RegisterSubGraphNodeType(id)
	require.NoError(s.t, err)
	return g, typeKey
}

func (s *staleValueGraph) editParameter(g *graph.Graph, id string) {
	s.edits = append(s.edits, func(v int) {
		require.NoError(s.t, errOf(g.UpdateParameter(id, []byte(fmt.Sprint(v)))))
	})
}

func (s *staleValueGraph) toggleWire(g *graph.Graph, from, fromPort, to, toPort string) {
	wired := true
	s.edits = append(s.edits, func(int) {
		if wired {
			require.NoError(s.t, errOf(g.DeleteNodeInputConnection(to, toPort)))
		} else {
			s.wire(g, from, fromPort, to, toPort)
		}
		wired = !wired
	})
}

// Two levels of nested placements, side by side, chained, run For Each and fed lists.
func newStaleValueGraph(t *testing.T) *staleValueGraph {
	s := &staleValueGraph{t: t, root: staleValueInstance()}
	const value = subgraph.ValuePortName

	var innerParam, innerTotal string
	inner, innerType := s.define("inner", func(g *graph.Graph) {
		in := boundary(t, g, subgraph.InputNodeTypeKey, "float64", "In")
		out := boundary(t, g, subgraph.OutputNodeTypeKey, "float64", "Out")
		pick := s.node(g, pickType)
		innerTotal, innerParam = s.node(g, liftedTotalType), s.node(g, "Float64")
		s.wire(g, in, value, pick, "A")
		s.wire(g, pick, "Out", innerTotal, "In.0")
		s.wire(g, innerParam, "Value", innerTotal, "In.1")
		s.wire(g, innerTotal, "Out", out, value)
	})

	var middleParam, middleTotal string
	middle, middleType := s.define("middle", func(g *graph.Graph) {
		in := boundary(t, g, subgraph.InputNodeTypeKey, "float64", "In")
		out := boundary(t, g, subgraph.OutputNodeTypeKey, "float64", "Out")
		side := boundary(t, g, subgraph.OutputNodeTypeKey, "float64", "Side")
		first, second := s.node(g, innerType), s.node(g, innerType)
		middleTotal, middleParam = s.node(g, liftedTotalType), s.node(g, "Float64")
		s.wire(g, in, value, first, "In")
		s.wire(g, first, "Out", second, "In")
		s.wire(g, second, "Out", middleTotal, "In.0")
		s.wire(g, middleParam, "Value", middleTotal, "In.1")
		s.wire(g, middleTotal, "Out", out, value)
		s.wire(g, first, "Out", side, value)
	})

	g := s.root.Graph
	a, b, cond := s.node(g, "Float64"), s.node(g, "Float64"), s.node(g, "Float64")
	lists := []string{s.node(g, floatArraySourceType), s.node(g, floatPairSourceType), s.node(g, floatSingletonSourceType)}
	head, tail, alone, switching, each := s.node(g, middleType), s.node(g, middleType), s.node(g, middleType), s.node(g, middleType), s.node(g, middleType)
	require.NoError(t, errOf(s.root.SetForEach(each, true)))
	pick, sum, total, switchingTotal := s.node(g, lazyPickType), s.node(g, floatArraySumType), s.node(g, liftedTotalType), s.node(g, liftedTotalType)
	s.wire(g, a, "Value", head, "In")
	s.wire(g, head, "Out", tail, "In")
	s.wire(g, b, "Value", alone, "In")
	s.wire(g, a, "Value", switching, "In")
	s.wire(g, lists[0], "Out", each, "In")
	s.wire(g, cond, "Value", pick, "Cond")
	s.wire(g, tail, "Out", pick, "A")
	s.wire(g, alone, "Out", pick, "B")
	s.wire(g, each, "Out", sum, "In")
	s.wire(g, pick, "Out", total, "In.0")
	s.wire(g, sum, "Out", total, "In.1")
	s.wire(g, head, "Side", total, "In.2")
	s.wire(g, switching, "Out", switchingTotal, "In.0")

	s.watched = []watchedPort{
		{head, "Out"}, {head, "Side"}, {tail, "Out"}, {alone, "Out"}, {switching, "Out"},
		{pick, "Out"}, {sum, "Out"}, {total, "Out"}, {switchingTotal, "Out"},
	}

	s.editParameter(g, a)
	s.editParameter(g, b)
	s.edits = append(s.edits, func(v int) {
		require.NoError(t, errOf(g.UpdateParameter(cond, []byte(fmt.Sprint(v%2)))))
	})
	s.editParameter(inner, innerParam)
	s.editParameter(middle, middleParam)
	s.toggleWire(inner, innerParam, "Value", innerTotal, "In.1")
	s.toggleWire(middle, middleParam, "Value", middleTotal, "In.1")

	tailReadsHead, switchingReadsList := true, false
	s.edits = append(s.edits,
		func(v int) { s.wire(g, lists[v%3], "Out", each, "In") },
		func(int) {
			if tailReadsHead {
				s.wire(g, b, "Value", tail, "In")
			} else {
				s.wire(g, head, "Out", tail, "In")
			}
			tailReadsHead = !tailReadsHead
		},
		func(v int) {
			if switchingReadsList {
				s.wire(g, a, "Value", switching, "In")
			} else {
				s.wire(g, lists[v%3], "Out", switching, "In")
			}
			switchingReadsList = !switchingReadsList
		},
	)
	return s
}

func (s *staleValueGraph) requireMatchesReload(r *rand.Rand, history []string) {
	got := make([]string, len(s.watched))
	order := r.Perm(len(s.watched))
	s.root.Evaluate(func() {
		for _, i := range order {
			got[i] = s.watched[i].read(s.root)
		}
	})

	saved, err := s.root.EncodeToAppSchema()
	require.NoError(s.t, err)
	reloaded := staleValueInstance()
	require.NoError(s.t, reloaded.ApplyAppSchema(saved))
	for i, w := range s.watched {
		require.Equal(s.t, w.read(reloaded), got[i], "%s.%s is stale after %v", w.node, w.port, history)
	}
}

func TestValuesMatchAReloadAfterRandomEdits(t *testing.T) {
	for seed := range int64(60) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(seed))
			s := newStaleValueGraph(t)
			var history []string
			for range 40 {
				edit, v := r.Intn(len(s.edits)), r.Intn(9)+1
				s.edits[edit](v)
				history = append(history, fmt.Sprintf("edit %d (%d)", edit, v))
				for range r.Intn(6) {
					s.watched[r.Intn(len(s.watched))].glance(s.root, r)
				}
				s.requireMatchesReload(r, history)
			}
		})
	}
}
