package catalog

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/EliCDavis/polyform/generator/enum"
	"github.com/EliCDavis/polyform/generator/graph"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
)

type Node struct {
	Name    string
	Type    string
	Info    string
	Inputs  map[string]Input
	Outputs map[string]Output
}

type Input struct {
	Type         Type
	Constant     Type
	ListConstant Type
	Variadic     bool
	Dynamic      bool
	Lifts        bool
	Description  string
	Default      string
}

type Output struct {
	Type        Type
	Dynamic     bool
	Lifts       bool
	Description string
}

func InputOf(t Type) Input {
	return Input{Type: t, Constant: t.Constant(), ListConstant: t.ListConstant()}
}

func Port[T any](ports map[string]T, name string) (string, bool) {
	if _, ok := ports[name]; ok {
		return name, true
	}
	for port := range ports {
		if strings.ReplaceAll(port, " ", "") == name {
			return port, true
		}
	}
	return "", false
}

func PortNames[T any](ports map[string]T) []string {
	names := slices.Sorted(maps.Keys(ports))
	for i, n := range names {
		names[i] = strings.ReplaceAll(n, " ", "")
	}
	return names
}

type Catalog struct {
	factory   *refutil.TypeFactory
	types     map[string]string
	ambiguous map[string][]string

	mu        sync.Mutex
	nodes     map[string]*Node
	allBuilt  bool
	portTypes map[string]string
	selectors map[Type][]*Node
	enums     map[Type][]string
}

func New(factory *refutil.TypeFactory) *Catalog {
	c := &Catalog{
		factory:   factory,
		types:     make(map[string]string),
		ambiguous: make(map[string][]string),
		nodes:     make(map[string]*Node),
		portTypes: make(map[string]string),
	}
	for _, registered := range factory.Types() {
		name := SourceName(registered)
		if other, taken := c.types[name]; taken {
			c.ambiguous[name] = append(c.ambiguous[name], other, registered)
			continue
		}
		c.types[name] = registered
	}
	for name := range c.ambiguous {
		delete(c.types, name)
	}
	return c
}

// Node reports found with a nil node for a registered type that is not a node.
func (c *Catalog) Node(name string) (node *Node, found bool) {
	registered, ok := c.types[strings.ReplaceAll(name, " ", "")]
	if !ok {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.node(registered), true
}

func (c *Catalog) Ambiguous(name string) []string {
	return c.ambiguous[strings.ReplaceAll(name, " ", "")]
}

func (c *Catalog) node(registered string) *Node {
	if n, built := c.nodes[registered]; built {
		return n
	}
	instance, ok := c.factory.New(registered).(nodes.Node)
	if !ok {
		c.nodes[registered] = nil
		return nil
	}
	schema := graph.BuildNodeTypeSchema(registered, instance)
	ports := instance.Inputs()
	n := &Node{
		Name:    SourceName(registered),
		Type:    registered,
		Info:    schema.Info,
		Inputs:  make(map[string]Input, len(schema.Inputs)),
		Outputs: make(map[string]Output, len(schema.Outputs)),
	}
	for port, in := range schema.Inputs {
		accepts := make([]Type, len(in.AcceptedTypes))
		for i, a := range in.AcceptedTypes {
			accepts[i] = typeOf(a)
		}
		input := Input{
			Type:         typeOf(in.Type),
			Constant:     typeOf(in.Type).Constant(accepts...),
			ListConstant: typeOf(in.Type).ListConstant(accepts...),
			Variadic:     in.IsArray,
			Dynamic:      in.Dynamic,
			Lifts:        slices.Contains(in.AcceptedTypes, "[]"+in.Type),
			Description:  in.Description,
		}
		if d, ok := ports[port].(nodes.Defaulted); ok {
			input.Default = d.Default()
		}
		n.Inputs[port] = input
		c.recordPortType(in.Type, false)
		for _, accepted := range in.AcceptedTypes {
			c.recordPortType(accepted, false)
		}
	}
	for port, out := range schema.Outputs {
		n.Outputs[port] = Output{Type: typeOf(out.Type), Dynamic: out.Dynamic, Lifts: out.Lifts, Description: out.Description}
		c.recordPortType(out.Type, true)
	}
	c.nodes[registered] = n
	return n
}

func (c *Catalog) recordPortType(registered string, prefer bool) {
	if registered == "" || registered == string(Any) || strings.HasPrefix(registered, "[]") {
		return
	}
	short := string(typeOf(registered))
	if _, taken := c.portTypes[short]; !taken || prefer {
		c.portTypes[short] = registered
	}
}

func (c *Catalog) RegisteredPortType(sourceName string) (string, bool) {
	sourceName = strings.ReplaceAll(sourceName, " ", "")
	switch sourceName {
	case "float64", "int", "string", "bool":
		return sourceName, true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.allBuilt {
		for _, registered := range c.factory.Types() {
			c.node(registered)
		}
		c.allBuilt = true
	}
	registered, ok := c.portTypes[sourceName]
	return registered, ok
}

func (c *Catalog) FieldSelectors(value Type) []*Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.selectors == nil {
		c.selectors = make(map[Type][]*Node)
		for _, name := range slices.Sorted(maps.Keys(c.types)) {
			base, _, _ := strings.Cut(name, "[")
			if dot := strings.LastIndex(base, "."); dot == -1 || !strings.HasPrefix(base[dot+1:], "Select") {
				continue
			}
			n := c.node(c.types[name])
			if n == nil || len(n.Inputs) != 1 {
				continue
			}
			for _, in := range n.Inputs {
				if !in.Dynamic {
					c.selectors[in.Type] = append(c.selectors[in.Type], n)
				}
			}
		}
	}
	return c.selectors[value]
}

func (c *Catalog) GoEnum(t Type) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enums == nil {
		c.enums = make(map[Type][]string)
		for _, definition := range enum.Definitions() {
			c.enums[typeOf(definition.TypeName())] = definition.Names()
		}
	}
	members, ok := c.enums[t]
	return members, ok
}

// GoEnumsNamed also takes an enum's name without its package, which several enums may share.
func (c *Catalog) GoEnumsNamed(name string) []Type {
	if _, ok := c.GoEnum(Type(name)); ok {
		return []Type{Type(name)}
	}
	var named []Type
	for _, enum := range slices.Sorted(maps.Keys(c.enums)) {
		if strings.HasSuffix(string(enum), "."+name) {
			named = append(named, enum)
		}
	}
	return named
}

func (c *Catalog) Suggest(name string) []string {
	pkg, typeName, _ := strings.Cut(name, ".")
	var out []string
	for candidate := range c.types {
		candidatePkg, candidateType, _ := strings.Cut(candidate, ".")
		base, _, _ := strings.Cut(candidateType, "[")
		sameType := strings.EqualFold(base, typeName)
		typo := candidatePkg == pkg && editDistance(strings.ToLower(base), strings.ToLower(typeName)) <= 2
		if sameType || typo {
			out = append(out, candidate)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), 5)]
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
