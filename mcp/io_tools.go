package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/schema"
	"github.com/EliCDavis/polyform/nodes"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type DescribeGraphInput struct {
	Scope    string   `json:"scope,omitempty" jsonschema:"the root graph if omitted, or a subgraph id to inspect its interior"`
	NodeIds  []string `json:"nodeIds,omitempty" jsonschema:"only describe these nodes (plus, for each, the nodes feeding its inputs so the wiring is readable in one call). Omit for every node. Use this instead of reading the whole graph to check one node's wiring."`
	NodeOnly bool     `json:"nodeOnly,omitempty" jsonschema:"with nodeIds: describe only those nodes, not the nodes feeding them. Their assignedInput still names every source. For a node with dozens of inputs, whose feeders would otherwise each be described in full."`
}

type PortReferenceSummary struct {
	NodeId string `json:"nodeId"`
	Port   string `json:"port"`
}

type NodeInstanceSummary struct {
	Id            string                          `json:"id"`
	Type          string                          `json:"type"`
	Name          string                          `json:"name,omitempty"`
	AssignedInput map[string]PortReferenceSummary `json:"assignedInput,omitempty" jsonschema:"input port name -> the output port feeding it"`
	Outputs       []string                        `json:"outputs,omitempty" jsonschema:"names of this node's output ports"`
	OpenInputs    map[string]string               `json:"openInputs,omitempty" jsonschema:"input ports with nothing wired into them yet, mapped to the type each accepts. This is the only place a subgraph instance's boundary inputs are listed, since get_node_types has no registered type to describe for one."`
	Literals      map[string]any                  `json:"literals,omitempty" jsonschema:"unwired inputs whose held value differs from the port's default, port name -> value. An open input not listed here is at its default."`
	IsParameter   bool                            `json:"isParameter,omitempty"`
	Value         any                             `json:"value,omitempty" jsonschema:"for a parameter (literal) node: its current value as JSON, so a number can be checked without reading the saved file. Omitted for large values such as images."`
	SubGraphId    string                          `json:"subGraphId,omitempty" jsonschema:"set if this node is an instance of a subgraph"`
	ForEach       bool                            `json:"forEach,omitempty" jsonschema:"set on a subgraph instance that runs once per item"`
}

const describeValueMaxBytes = 2048

// parameterValue extracts a parameter's currentValue through its JSON
// form, which is the one representation every parameter type shares.
func parameterValue(p schema.Parameter) any {
	data, err := json.Marshal(p)
	if err != nil || len(data) > describeValueMaxBytes {
		return nil
	}
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return nil
	}
	return fields["currentValue"]
}

type ProducerSummary struct {
	Name   string `json:"name"`
	NodeId string `json:"nodeId"`
	Port   string `json:"port"`
}

type VariableSummary struct {
	Path        string   `json:"path"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Value       any      `json:"value"`
	Members     []string `json:"members,omitempty" jsonschema:"for an enum variable: the member names it takes"`
	References  []string `json:"references,omitempty" jsonschema:"every place the variable is read, as 'consumerNodeId.Port' (root) or 'subgraphId/consumerNodeId.Port' - the ports a change to this variable reaches, and what to rewire if it is replaced. Omitted from describe_graph."`
}

// DescribeGraphOutput is a flattened, schema-safe view of a graph.Instance's
// state. It deliberately avoids returning generator/schema.Graph directly:
// that type's Variables field is a self-referential tree
// (schema.NestedGroup[Variable]) which the MCP SDK's reflection-based
// output-schema generator cannot represent.
type DescribeGraphOutput struct {
	Name        string                `json:"name,omitempty" jsonschema:"only meaningful for the root graph; set via set_graph_info"`
	Description string                `json:"description,omitempty"`
	Version     string                `json:"version,omitempty"`
	Nodes       []NodeInstanceSummary `json:"nodes"`
	Producers   []ProducerSummary     `json:"producers,omitempty"`
	Variables   []VariableSummary     `json:"variables,omitempty"`
	SubGraphs   []SubgraphSummary     `json:"subGraphs,omitempty"`
}

func summarizeGraph(g schema.Graph) DescribeGraphOutput {
	var out DescribeGraphOutput

	for id, n := range g.Nodes {
		summary := NodeInstanceSummary{
			Id:          id,
			Type:        n.Type,
			Name:        n.Name,
			IsParameter: n.Parameter != nil,
			SubGraphId:  n.SubGraphId,
			ForEach:     n.ForEach,
		}
		if n.Parameter != nil {
			summary.Value = parameterValue(n.Parameter)
		}
		for port, ref := range n.AssignedInput {
			if summary.AssignedInput == nil {
				summary.AssignedInput = map[string]PortReferenceSummary{}
			}
			summary.AssignedInput[port] = PortReferenceSummary{NodeId: ref.NodeId, Port: ref.PortName}
		}
		for port := range n.Output {
			summary.Outputs = append(summary.Outputs, port)
		}
		sort.Strings(summary.Outputs)
		out.Nodes = append(out.Nodes, summary)
	}
	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].Id < out.Nodes[j].Id })

	for name, p := range g.Producers {
		out.Producers = append(out.Producers, ProducerSummary{Name: name, NodeId: p.NodeID, Port: p.Port})
	}
	sort.Slice(out.Producers, func(i, j int) bool { return out.Producers[i].Name < out.Producers[j].Name })

	g.Variables.Traverse(func(path string, v schema.Variable) bool {
		out.Variables = append(out.Variables, VariableSummary{
			Path:        path,
			Description: v.Description,
			Type:        v.Type,
			Value:       v.Value,
		})
		return true
	})
	sort.Slice(out.Variables, func(i, j int) bool { return out.Variables[i].Path < out.Variables[j].Path })

	for id, sg := range g.SubGraphs {
		out.SubGraphs = append(out.SubGraphs, SubgraphSummary{Id: id, Name: sg.Name, Description: sg.Description})
	}
	sort.Slice(out.SubGraphs, func(i, j int) bool { return out.SubGraphs[i].Id < out.SubGraphs[j].Id })

	return out
}

// addOpenInputs fills in each node's still-unwired input ports and the
// type each wants. The schema only carries inputs that already have a
// connection, so a freshly placed node - and a subgraph instance in
// particular, which has no registered type for get_node_types to describe
// - showed up with its outputs and nothing else. A build wired guessed
// ports into a tapered-curve instance for exactly this reason.
func addOpenInputs(inst *graph.Graph, out *DescribeGraphOutput) {
	literals := inst.Schema().Nodes
	for i := range out.Nodes {
		node := inst.Node(out.Nodes[i].Id)
		if node == nil {
			continue
		}
		defaults := inst.Root().NodeTypeSchema(out.Nodes[i].Type, node).Inputs
		for _, port := range node.Inputs() {
			name := portLabel(port)
			if _, wired := out.Nodes[i].AssignedInput[name]; wired {
				continue
			}
			if single, ok := port.(nodes.SingleValueInputPort); ok && single.Value() != nil {
				if !holdsLiteral(inst, single.Value()) {
					continue
				}
				held := literals[out.Nodes[i].Id].Literals[name]
				if !bytes.Equal(held, defaults[name].Default) {
					if out.Nodes[i].Literals == nil {
						out.Nodes[i].Literals = map[string]any{}
					}
					out.Nodes[i].Literals[name] = decodeJSON(held)
				}
			}
			if array, ok := port.(nodes.ArrayValueInputPort); ok && len(array.Value()) > 0 {
				continue
			}

			portType := "unknown"
			if typed, ok := port.(nodes.Typed); ok {
				portType = typed.Type()
			}
			if _, isArray := port.(nodes.ArrayValueInputPort); isArray {
				portType += " (array port - connect one element at a time)"
			}
			if out.Nodes[i].OpenInputs == nil {
				out.Nodes[i].OpenInputs = map[string]string{}
			}
			out.Nodes[i].OpenInputs[name] = portType
		}
	}
}

// filterNodes narrows out.Nodes to the requested ids and, with feeders,
// their direct upstream nodes. Producers, variables and subgraphs are
// dropped: a caller asking about specific nodes wants their wiring, not the
// graph header.
func filterNodes(out *DescribeGraphOutput, ids []string, feeders bool) error {
	byID := make(map[string]NodeInstanceSummary, len(out.Nodes))
	for _, n := range out.Nodes {
		byID[n.Id] = n
	}

	keep := map[string]bool{}
	var missing []string
	for _, id := range ids {
		n, ok := byID[id]
		if !ok {
			missing = append(missing, id)
			continue
		}
		keep[id] = true
		if !feeders {
			continue
		}
		for _, ref := range n.AssignedInput {
			keep[ref.NodeId] = true
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("no node exists with id %s", strings.Join(missing, ", "))
	}

	filtered := out.Nodes[:0]
	for _, n := range out.Nodes {
		if keep[n.Id] {
			filtered = append(filtered, n)
		}
	}
	out.Nodes = filtered
	out.Producers = nil
	out.Variables = nil
	out.SubGraphs = nil
	return nil
}

func (s *Server) describeGraph(ctx context.Context, req *mcpsdk.CallToolRequest, in DescribeGraphInput) (*mcpsdk.CallToolResult, DescribeGraphOutput, error) {
	var out DescribeGraphOutput
	var err error
	s.atomic(&err, func() error {
		inst, e := s.resolveScope(in.Scope)
		if e != nil {
			return e
		}
		out = summarizeGraph(inst.Schema())
		addOpenInputs(inst, &out)
		for i := range out.Variables {
			out.Variables[i].Members = s.enumMembers(out.Variables[i].Type)
		}
		if len(in.NodeIds) > 0 {
			// A question about specific nodes doesn't need the graph's
			// header repeated back every time.
			return filterNodes(&out, in.NodeIds, !in.NodeOnly)
		}
		details := s.graph.Details()
		out.Name, out.Description, out.Version = details.Name, details.Description, details.Version
		return nil
	})
	return nil, out, err
}

type SetGraphInfoInput struct {
	SubgraphId  string `json:"subgraphId,omitempty" jsonschema:"set this subgraph's name and description instead of the root graph's. A subgraph has no version."`
	Name        string `json:"name,omitempty" jsonschema:"if set, replaces the graph's display name"`
	Description string `json:"description,omitempty" jsonschema:"if set, replaces the graph's description"`
	Version     string `json:"version,omitempty" jsonschema:"if set, replaces the graph's version string"`
}

type SetGraphInfoOutput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
}

func (s *Server) setGraphInfo(ctx context.Context, req *mcpsdk.CallToolRequest, in SetGraphInfoInput) (*mcpsdk.CallToolResult, SetGraphInfoOutput, error) {
	var out SetGraphInfoOutput
	var err error
	s.atomic(&err, func() error {
		if in.SubgraphId != "" {
			if in.Version != "" {
				return fmt.Errorf("a subgraph has no version; set version without subgraphId")
			}
			current, ok := s.graph.Schema().SubGraphs[in.SubgraphId]
			if !ok {
				return fmt.Errorf("no subgraph %q", in.SubgraphId)
			}
			out.Name, out.Description = current.Name, current.Description
			if in.Name != "" {
				out.Name = in.Name
			}
			if in.Description != "" {
				out.Description = in.Description
			}
			return s.graph.SetSubGraphInfo(in.SubgraphId, out.Name, out.Description, current.Group)
		}

		details := s.graph.Details()
		if in.Name != "" {
			details.Name = in.Name
		}
		if in.Description != "" {
			details.Description = in.Description
		}
		if in.Version != "" {
			details.Version = in.Version
		}
		s.graph.SetDetails(details)
		out.Name, out.Description, out.Version = details.Name, details.Description, details.Version
		return nil
	})
	return nil, out, err
}

type RenderMermaidInput struct{}

type RenderMermaidOutput struct {
	Mermaid string `json:"mermaid" jsonschema:"a mermaid flowchart of the root graph's nodes and connections, for visual sanity-checking"`
}

func (s *Server) renderMermaid(ctx context.Context, req *mcpsdk.CallToolRequest, in RenderMermaidInput) (*mcpsdk.CallToolResult, RenderMermaidOutput, error) {
	var out RenderMermaidOutput
	var err error
	s.atomic(&err, func() error {
		var buf bytes.Buffer
		if e := graph.WriteMermaid(s.graph, &buf); e != nil {
			return e
		}
		out.Mermaid = buf.String()
		return nil
	})
	return nil, out, err
}

type SaveGraphInput struct {
	Path string `json:"path" jsonschema:"filesystem path to write the graph JSON to, relative to the active project folder when one is open; the result is directly loadable in polyform edit/generate"`
}

type SaveGraphOutput struct {
	Path string `json:"path"`
}

func (s *Server) saveGraph(ctx context.Context, req *mcpsdk.CallToolRequest, in SaveGraphInput) (*mcpsdk.CallToolResult, SaveGraphOutput, error) {
	var out SaveGraphOutput
	var err error
	s.atomic(&err, func() error {
		path := s.projectPath(in.Path)
		s.layoutAllScopes()
		data, e := s.graph.EncodeToAppSchema()
		if e != nil {
			return e
		}
		if e := os.WriteFile(path, data, 0o644); e != nil {
			return e
		}

		// A deliberate save covers everything the autosave was protecting,
		// so it can go - suppress this same call's own post-success
		// autosave (from atomic()) or it would immediately recreate it.
		if s.projectDir != "" {
			os.Remove(filepath.Join(s.projectDir, autosaveFileName))
			s.suppressNextAutosave = true
		}

		out.Path = path
		return nil
	})
	return nil, out, err
}

type LoadGraphInput struct {
	Path string `json:"path" jsonschema:"filesystem path to an existing graph JSON file to load, relative to the active project folder when one is open; replaces the current in-memory graph"`
}

type LoadGraphOutput struct {
	Loaded bool `json:"loaded"`
}

func (s *Server) loadGraph(ctx context.Context, req *mcpsdk.CallToolRequest, in LoadGraphInput) (*mcpsdk.CallToolResult, LoadGraphOutput, error) {
	var out LoadGraphOutput
	var err error
	s.atomic(&err, func() error {
		data, e := os.ReadFile(s.projectPath(in.Path))
		if e != nil {
			return e
		}
		if e := s.graph.ApplyAppSchema(data); e != nil {
			return e
		}
		out.Loaded = true
		return nil
	})
	return nil, out, err
}

type SetProducerInput struct {
	NodeId string `json:"nodeId" jsonschema:"id of the node whose output produces a manifest artifact, e.g. a gltf.ManifestNode"`
	Port   string `json:"port" jsonschema:"name of the manifest-producing output port"`
	Name   string `json:"name" jsonschema:"folder name for this producer's files under generate's output dir, e.g. 'chair'"`
}

type SetProducerOutput struct {
	Name string `json:"name"`
}

func (s *Server) setProducer(ctx context.Context, req *mcpsdk.CallToolRequest, in SetProducerInput) (*mcpsdk.CallToolResult, SetProducerOutput, error) {
	var out SetProducerOutput
	var err error
	s.atomic(&err, func() error {
		if e := s.graph.SetNodeAsProducer(in.NodeId, in.Port, in.Name); e != nil {
			return e
		}
		out.Name = in.Name
		return nil
	})
	return nil, out, err
}

type GenerateInput struct {
	OutputDir string `json:"outputDir,omitempty" jsonschema:"folder to write every producer's output artifacts into, one subfolder per producer; relative to the project while one is active. Omit while a project is active to write to <project>/dist."`
}

type GenerateOutput struct {
	OutputDir string   `json:"outputDir" jsonschema:"the folder written to"`
	Files     []string `json:"files" jsonschema:"paths of every file written"`

	NodeErrors []NodeError `json:"nodeErrors,omitempty" jsonschema:"errors recorded by nodes while the export ran, including inside subgraph instances. A failed node does not stop the export - it writes an empty or zero value in place of its part - so check this before calling an export good"`
}

func (s *Server) generate(ctx context.Context, req *mcpsdk.CallToolRequest, in GenerateInput) (*mcpsdk.CallToolResult, GenerateOutput, error) {
	var out GenerateOutput
	var err error
	s.atomic(&err, func() error {
		dir := s.projectPath(in.OutputDir)
		if dir == "" {
			if s.projectDir == "" {
				return fmt.Errorf("pass 'outputDir', or start_project first so it can default to <project>/dist")
			}
			dir = filepath.Join(s.projectDir, "dist")
		}
		out.OutputDir = dir
		e := graph.WriteToFolder(s.graph, dir)
		out.NodeErrors = collectNodeErrors(s.graph.Graph)
		if e != nil {
			return withNodeErrors(e, out.NodeErrors)
		}
		return filepath.Walk(dir, func(p string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !info.IsDir() {
				out.Files = append(out.Files, p)
			}
			return nil
		})
	})
	return nil, out, err
}

func (s *Server) registerIOTools() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "describe_graph",
		Description: "Inspect the current state of the graph (or a subgraph's interior): its name/description/version, every node, its type, connections, and named producers. The full listing is large; pass nodeIds to see just the nodes you care about and what feeds them.",
	}, s.describeGraph)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "set_graph_info",
		Description: "Set the root graph's display name, description, and/or version string (the top-level metadata saved alongside it, shown e.g. in polyform edit), or with subgraphId, a subgraph's name and description. Only fields you provide are changed; omit a field to leave it as-is.",
	}, s.setGraphInfo)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "render_mermaid",
		Description: "Render the root graph as a Mermaid flowchart, for a quick visual sanity check of node structure.",
	}, s.renderMermaid)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "save_graph",
		Description: "Persist the current graph to a JSON file on disk, loadable later with load_graph or in polyform edit/generate.",
	}, s.saveGraph)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "load_graph",
		Description: "Replace the current in-memory graph with one loaded from a JSON file on disk.",
	}, s.loadGraph)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "set_producer",
		Description: "Name a node's manifest-producing output so generate writes its files to <outputDir>/<name>/. The manifest sets the file names inside that folder.",
	}, s.setProducer)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "generate",
		Description: "Execute every manifest-producing output in the graph and write the resulting artifacts to a folder on disk. With a project active, no arguments are needed: output goes to <project>/dist.",
	}, s.generate)
}
