package emit

import (
	"encoding/json"

	"github.com/EliCDavis/polyform/generator/enum"
	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/persistence"
	"github.com/EliCDavis/polyform/generator/schema"
	"github.com/EliCDavis/polyform/generator/subgraph"
)

// Scope is the subgraph id, or "" for the root graph.
type Embed struct {
	Scope  string
	NodeID string
	Data   []byte
}

func App(program *ir.Program) (persistence.App, []Embed) {
	app := persistence.App{
		Name:        program.Name,
		Description: program.Description,
		Version:     program.Version,
		Producers:   make(map[string]schema.Producer, len(program.Producers)),
	}
	var embeds []Embed
	app.Nodes, embeds = nodes(program.Root, embeds)

	for _, g := range program.Graphs {
		if app.SubGraphs == nil {
			app.SubGraphs = make(map[string]persistence.SubGraph, len(program.Graphs))
		}
		definition := persistence.SubGraph{Name: g.Name, Description: g.Description}
		definition.Nodes, embeds = nodes(g, embeds)
		app.SubGraphs[g.Name] = definition
	}

	for _, e := range program.Enums {
		if app.Enums == nil {
			app.Enums = make(map[string]persistence.Enum, len(program.Enums))
		}
		members := make([]enum.Member, len(e.Members))
		for i, member := range e.Members {
			members[i] = enum.Member{Name: member}
		}
		app.Enums[e.Name] = persistence.Enum{Name: e.Name, Description: e.Description, Members: members}
	}

	variables := make(map[string]persistence.Variable, len(program.Variables))
	for _, v := range program.Variables {
		variables[v.Path] = persistence.Variable{Description: v.Description, Data: marshal(map[string]any{"type": v.Type, "value": v.Value})}
	}
	app.Variables = schema.Nest(variables)

	for _, profile := range program.Profiles {
		if app.Profiles == nil {
			app.Profiles = make(map[string]persistence.Profile, len(program.Profiles))
		}
		app.Profiles[profile.Name] = persistence.Profile{Data: profile.Values}
	}

	for _, set := range program.VariantSets {
		if app.Variants == nil {
			app.Variants = make(map[string]persistence.VariantSet, len(program.VariantSets))
		}
		dimensions := make(map[string]json.RawMessage, len(set.Dimensions))
		for _, d := range set.Dimensions {
			data := map[string]any{"values": d.Values}
			if d.Values == nil {
				data = map[string]any{"min": d.Min, "max": d.Max, "samples": d.Samples}
			}
			dimensions[d.Variable] = marshal(map[string]any{"type": d.Kind, "data": data})
		}
		app.Variants[set.Name] = persistence.VariantSet{Dimensions: dimensions}
	}

	for _, producer := range program.Producers {
		app.Producers[producer.Name] = schema.Producer{NodeID: producer.Node, Port: producer.Port}
	}
	return app, embeds
}

func nodes(g ir.Graph, embeds []Embed) (map[string]persistence.Node, []Embed) {
	out := make(map[string]persistence.Node, len(g.Nodes))
	for _, n := range g.Nodes {
		out[n.ID] = node(n)
		if n.Embed != nil {
			embeds = append(embeds, Embed{Scope: g.Name, NodeID: n.ID, Data: n.Embed})
		}
	}
	return out, embeds
}

func node(n *ir.Node) persistence.Node {
	out := persistence.Node{Literals: n.Literals}
	for port, from := range n.Inputs {
		if out.AssignedInput == nil {
			out.AssignedInput = make(map[string]schema.PortReference, len(n.Inputs))
		}
		out.AssignedInput[port] = schema.PortReference{NodeId: from.Node, PortName: from.Port}
	}

	switch n.Kind {
	case ir.Call:
		out.Type = n.NodeType
		if n.Embed != nil {
			out.Data = marshal(map[string]string{"name": n.Name})
		}
	case ir.GraphCall:
		out.Type = subgraph.RuntimeTypePrefix + n.Graph
		if n.Each {
			out.Data = marshal(map[string]bool{"each": true})
		}
	case ir.EnumMembers:
		out.Type = graph.EnumMembersTypePath(n.Enum)
	case ir.Constant:
		out.Type, out.Data = n.NodeType, held(n)
	case ir.EnumConstant:
		out.Type, out.Data = graph.EnumParameterTypePath(n.Enum), held(n)
	case ir.VariableRead:
		out.Type, out.Variable = n.Variable, &n.Variable
	case ir.Parameter:
		out.Type, out.Data = subgraph.InputNodeTypeKey, port(n)
	case ir.Result:
		out.Type, out.Data = subgraph.OutputNodeTypeKey, port(n)
	}
	return out
}

func held(n *ir.Node) json.RawMessage {
	return marshal(map[string]any{"name": n.Name, "description": n.Description, "currentValue": n.Value})
}

func port(n *ir.Node) json.RawMessage {
	return marshal(map[string]string{"portName": n.Name, "portType": n.PortType})
}

func marshal(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}
