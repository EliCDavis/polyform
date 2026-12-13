// Package mcp exposes polyform's existing node-graph construction API
// (github.com/EliCDavis/polyform/generator/graph) as a set of tools callable
// over the Model Context Protocol. It has no knowledge of language models,
// prompts, or agents: it only adapts existing, non-LLM graph.Instance
// methods (CreateNode, ConnectNodes, CreateSubGraph, ...) into MCP tool
// calls. Whatever connects to this server over stdio decides what to build.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/graph/history"
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/nodes"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Server wraps a single polyform graph.Instance and exposes tools for
// building it over MCP.
type Server struct {
	graph *graph.Instance
	sdk   *mcpsdk.Server
	mu    sync.Mutex
	nodes *catalog.Catalog

	// projectDir, once set by start_project, is where autosaveLocked writes
	// after every successful tool call. Empty means no project is active
	// and autosaving is disabled.
	projectDir string

	// suppressNextAutosave skips exactly one post-call autosave - set right
	// after save_graph deliberately deletes the autosave file, so that
	// deletion isn't immediately undone by atomic()'s own post-call
	// autosave for that same call.
	suppressNextAutosave bool

	// Set when a failed call could not be rolled back, so the last good
	// autosave is not overwritten by the broken graph that call left.
	// Cleared by load_graph and start_project.
	damaged bool

	// The tool being dispatched, recorded by middleware so atomic can label
	// its undo step without every tool passing its own name down.
	currentTool string

	// Each tool's latest arguments, attached to an issue observed through it.
	lastCalls map[string]string
}

// NewServer creates an MCP server backed by the given graph instance. The
// instance is mutated in place by the tools this server registers, so
// callers should not otherwise touch it concurrently.
func NewServer(g *graph.Instance) *Server {
	s := &Server{graph: g, lastCalls: map[string]string{}, nodes: catalog.New(registry.Types())}
	s.sdk = mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "polyform",
		Version: "0.1.0",
	}, nil)
	s.registerNodeTools()
	s.registerPruneTools()
	s.registerSubgraphTools()
	s.registerEnumTools()
	s.registerOutlineTools()
	s.registerIOTools()
	s.registerRenderTools()
	s.registerVariableTools()
	s.registerProfileTools()
	s.registerProfileGraphTool()
	s.registerVariantSetTools()
	s.registerProjectTools()
	s.registerEquationTools()
	s.registerFieldTools()
	s.registerEvaluateTools()
	s.registerManifestTools()
	s.registerTaperedCurveTools()
	s.registerVertexColorGradientTools()
	s.registerFlushPositionTools()
	s.registerSphereSurfacePointTools()
	s.registerHistoryTools()
	s.registerIssueTools()
	s.registerLangTools()

	s.sdk.AddReceivingMiddleware(func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, req mcpsdk.Request) (mcpsdk.Result, error) {
			if call, ok := req.(*mcpsdk.CallToolRequest); ok {
				s.mu.Lock()
				s.currentTool = call.Params.Name
				if call.Params.Name != "report_issue" {
					s.lastCalls[call.Params.Name] = string(call.Params.Arguments)
				}
				s.mu.Unlock()
			}
			return next(ctx, method, req)
		}
	})
	return s
}

// Serve runs the server over stdin/stdout until the client disconnects or
// ctx is cancelled.
func (s *Server) Serve(ctx context.Context) error {
	return s.sdk.Run(ctx, &mcpsdk.StdioTransport{})
}

// Connect binds the server to an arbitrary MCP transport (e.g. an
// in-memory transport for tests) rather than stdio. Most callers want
// Serve instead.
func (s *Server) Connect(ctx context.Context, t mcpsdk.Transport, opts *mcpsdk.ServerSessionOptions) (*mcpsdk.ServerSession, error) {
	return s.sdk.Connect(ctx, t, opts)
}

// atomic runs one tool call as a single undoable step against the root
// graph: a call that fails partway, by error or by a panic in node code, is
// rolled back rather than left half applied, and a call that succeeds can be
// undone and is autosaved to the active project.
func (s *Server) atomic(err *error, f func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	recovering := s.currentTool == "load_graph" || s.currentTool == "start_project"
	if s.damaged && !recovering {
		*err = s.damagedError()
		return
	}

	*err = s.graph.History().Transact(s.currentTool, f)
	if errors.Is(*err, history.ErrRollbackFailed) {
		s.damaged = true
		*err = errors.Join(*err, s.damagedError())
		return
	}
	if *err == nil {
		if recovering {
			s.damaged = false
		}
		s.autosaveLocked()
	}
}

func (s *Server) damagedError() error {
	if s.projectDir == "" {
		return fmt.Errorf("an earlier call failed and could not be rolled back, so the graph may be missing nodes or subgraphs. load_graph the last saved graph.json before continuing")
	}
	return fmt.Errorf("an earlier call failed and could not be rolled back, so the graph may be missing nodes or subgraphs. Autosave is paused so %s keeps the graph from before that call: load_graph it before continuing",
		filepath.Join(s.projectDir, autosaveFileName))
}

// autosaveLocked writes the current graph state to the active project's
// autosave file. A no-op if no project is active. Best-effort: a failure
// here doesn't fail the tool call that triggered it - the safety net
// having a problem shouldn't turn an otherwise-successful graph mutation
// into a reported error. Caller must already hold s.mu.
func (s *Server) autosaveLocked() {
	if s.suppressNextAutosave {
		s.suppressNextAutosave = false
		return
	}
	if s.projectDir == "" {
		return
	}

	s.layoutAllScopes()
	data, err := s.graph.EncodeToAppSchema()
	if err != nil {
		return
	}

	path := filepath.Join(s.projectDir, autosaveFileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	os.Rename(tmp, path)
}

// resolveScope returns the graph.Instance a tool call should operate on:
// the root graph when scope is empty, or the named subgraph's own instance
// otherwise.
func (s *Server) resolveScope(scope string) (*graph.Graph, error) {
	if scope == "" {
		return s.graph.Graph, nil
	}
	return s.graph.SubGraphInstance(scope)
}

// lookupNode is inst.Node for an id a caller passed in, nil when inst has
// no such node. inst.Node panics on one.
func lookupNode(inst *graph.Graph, id string) nodes.Node {
	if !inst.HasNodeWithId(id) {
		return nil
	}
	return inst.Node(id)
}

// explainMissingNode appends, to a graph-layer "no node with id X" error,
// the scopes that do hold an X. Node ids restart at Node-0 inside every
// subgraph, so the most common way to hit this is a call that named a
// subgraph's node and forgot 'scope' - which the bare error reads as the
// node not existing at all.
func (s *Server) explainMissingNode(scope, nodeID string, err error) error {
	if err == nil || nodeID == "" {
		return err
	}
	msg := err.Error()
	if !strings.Contains(msg, "no node exists with id") && !strings.Contains(msg, "no node registered with ID") {
		return err
	}
	if !strings.Contains(msg, nodeID) {
		return err
	}

	var elsewhere []string
	if scope != "" && s.graph.HasNodeWithId(nodeID) {
		elsewhere = append(elsewhere, "the root graph")
	}
	for id := range s.graph.Schema().SubGraphs {
		if id == scope {
			continue
		}
		if inst, e := s.graph.SubGraphInstance(id); e == nil && inst.HasNodeWithId(nodeID) {
			elsewhere = append(elsewhere, fmt.Sprintf("subgraph %q", id))
		}
	}
	if len(elsewhere) == 0 {
		return err
	}
	sort.Strings(elsewhere)
	where := "the root graph"
	if scope != "" {
		where = fmt.Sprintf("subgraph %q", scope)
	}
	return fmt.Errorf("%w - not in %s, but %s does have a %s; node ids restart inside every subgraph, so pass the right 'scope'", err, where, strings.Join(elsewhere, " and "), nodeID)
}
