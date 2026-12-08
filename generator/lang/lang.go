package lang

import (
	_ "embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/emit"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/lower"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/EliCDavis/polyform/generator/persistence"
)

//go:embed reference.md
var Reference string

type (
	Options   = lower.Options
	EmbedFile = emit.Embed
)

type Result struct {
	App      persistence.App
	Warnings syntax.Diagnostics
	Embeds   []EmbedFile
	// Positions is keyed by node id.
	Positions map[string]syntax.Position
}

func Compile(file *syntax.File, nodes *catalog.Catalog, options ...Options) (Result, error) {
	var option Options
	if len(options) > 0 {
		option = options[0]
	}
	program, warnings, err := lower.Program(file, nodes, option)

	result := Result{Warnings: warnings, Positions: make(map[string]syntax.Position)}
	result.App, result.Embeds = emit.App(program)
	for _, g := range append([]ir.Graph{program.Root}, program.Graphs...) {
		for _, node := range g.Nodes {
			if _, taken := result.Positions[node.ID]; !taken {
				result.Positions[node.ID] = node.Position
			}
		}
	}
	return result, err
}

func Build(source string, config graph.Config, options ...Options) (*graph.Instance, syntax.Diagnostics, error) {
	file, err := syntax.Parse(source)
	if err != nil {
		return nil, nil, err
	}
	result, err := Compile(file, catalog.New(config.TypeFactory), options...)
	if err != nil {
		return nil, result.Warnings, err
	}
	instance := graph.New(config)
	if err := Load(instance, result); err != nil {
		return nil, result.Warnings, err
	}
	return instance, result.Warnings, nil
}

func Load(instance *graph.Instance, result Result) error {
	if err := instance.ApplyApp(result.App); err != nil {
		return fmt.Errorf("loading the compiled graph: %s", result.locate(err.Error()))
	}
	for _, embed := range result.Embeds {
		target := instance.Graph
		if embed.Scope != "" {
			var err error
			if target, err = instance.SubGraphInstance(embed.Scope); err != nil {
				return err
			}
		}
		if _, err := target.UpdateParameter(embed.NodeID, embed.Data); err != nil {
			return fmt.Errorf("loading the embedded file into %s: %w", embed.NodeID, err)
		}
	}
	return nil
}

var namedNode = regexp.MustCompile(`node "?([\pL\pN_-]+)`)

func (r Result) locate(message string) string {
	var at []string
	seen := map[string]bool{}
	for _, match := range namedNode.FindAllStringSubmatch(message, -1) {
		id := match[1]
		if pos, ok := r.Positions[id]; ok && !seen[id] {
			at = append(at, fmt.Sprintf("%s is at %s", id, pos))
		}
		seen[id] = true
	}
	if len(at) == 0 {
		return message
	}
	return message + " (" + strings.Join(at, ", ") + ")"
}
