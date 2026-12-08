package lower

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

const (
	outPort         = "Out"
	valuePort       = "Value"
	defaultPort     = "default"
	anonymousPrefix = "Anon-Node-"
)

type Options struct {
	Path     string
	ReadFile func(name string) ([]byte, error)
}

type symbolKind int

const (
	unresolved symbolKind = iota
	resolving
	broken
	nodeSymbol
	constantSymbol
	aliasSymbol
	parameterSymbol
	variableSymbol
	variableReadSymbol
	groupSymbol
	producerSymbol
	profileSymbol
	variantSetSymbol
)

// Which fields are set depends on kind.
type symbol struct {
	scope       *scope
	kind        symbolKind
	id          string
	name        string
	position    syntax.Position
	description string
	expression  syntax.Expression
	embed       string
	expected    catalog.Type

	node          *ir.Node
	signature     *catalog.Node
	typeArguments map[string]string
	lifted        bool

	value     constant.Value
	valueType catalog.Type
	consumers []catalog.Type
	encoded   json.RawMessage

	alias  wire
	target *symbol

	// label is the Name: argument of a project declaration, given its checked arguments.
	label        string
	given        arguments
	variablePath string
	parent       *symbol
}

type wire struct {
	node   string
	port   string
	typ    catalog.Type
	source *symbol
}

// The zero operand stands for something left out, such as a slice bound.
type operand struct {
	wire     *wire
	constant *constant.Value
}

func (o operand) present() bool {
	return o.wire != nil || o.constant != nil
}

func (o operand) isList() bool {
	if o.wire != nil {
		return o.wire.typ.IsList()
	}
	return o.constant != nil && o.constant.Kind == constant.List
}

func wired(source *symbol, port string, typ catalog.Type) operand {
	return operand{wire: &wire{node: source.id, port: port, typ: typ, source: source}}
}

func constantOf(v constant.Value) operand {
	return operand{constant: &v}
}

type scope struct {
	id      string
	graph   *syntax.Graph
	symbols map[string]*symbol
	order   []string
	nodes   map[string]*symbol
	roots   []string
	// used names are spared the warning that they feed nothing.
	used map[string]bool
	// rootCopies shares this graph's nodes; a copy whose name is in its locals takes an anonymous id.
	rootCopies *scope
	locals     map[string]*symbol
}

func newScope(id string, graph *syntax.Graph) *scope {
	return &scope{
		id:      id,
		graph:   graph,
		symbols: make(map[string]*symbol),
		nodes:   make(map[string]*symbol),
		used:    make(map[string]bool),
	}
}

type lowerer struct {
	catalog   *catalog.Catalog
	options   Options
	errors    syntax.Diagnostics
	warnings  syntax.Diagnostics
	anonymous int
	root      *scope
	scopes    map[string]*scope
	graphs    map[string]*syntax.Graph
	enums     map[string]*syntax.Enum
	lowering  map[string]bool
	imported  map[string]bool
	variables map[string]*symbol
	labels    map[string]bool
	program   *ir.Program
}

func Program(file *syntax.File, nodes *catalog.Catalog, options Options) (*ir.Program, syntax.Diagnostics, error) {
	l := &lowerer{
		catalog:   nodes,
		options:   options,
		root:      newScope("", nil),
		scopes:    make(map[string]*scope),
		graphs:    make(map[string]*syntax.Graph),
		enums:     make(map[string]*syntax.Enum),
		lowering:  make(map[string]bool),
		imported:  make(map[string]bool),
		variables: make(map[string]*symbol),
		labels:    make(map[string]bool),
		program: &ir.Program{
			Name:        file.Header["Name"],
			Description: file.Header["Description"],
			Version:     file.Header["Version"],
		},
	}
	if l.options.ReadFile == nil {
		l.options.ReadFile = os.ReadFile
	}

	if options.Path != "" {
		l.imported[filepath.Clean(options.Path)] = true
	}
	l.importFiles(file, options.Path)
	l.declare(file, true)

	for _, name := range sortedKeys(l.graphs) {
		l.lowerGraph(name)
	}
	for _, name := range l.root.order {
		l.resolve(l.root.symbols[name])
	}

	l.assignVariablePaths()
	l.typeConstants(l.root)
	for _, name := range sortedKeys(l.scopes) {
		l.typeConstants(l.scopes[name])
	}
	l.declareProfiles()
	l.declareVariantSets()

	l.finish()
	if len(l.errors) > 0 {
		l.errors.Sort()
		return l.program, l.warnings, l.errors
	}
	return l.program, l.warnings, nil
}

func (l *lowerer) report(pos syntax.Position, format string, args ...any) {
	l.errors.Add(pos, format, args...)
}

func (l *lowerer) warn(pos syntax.Position, format string, args ...any) {
	l.warnings.Add(pos, format, args...)
}

type bailout struct{}

func (l *lowerer) fail(pos syntax.Position, format string, args ...any) {
	l.report(pos, format, args...)
	panic(bailout{})
}

func (l *lowerer) attempt(work func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, bailed := r.(bailout); !bailed {
				panic(r)
			}
		}
	}()
	work()
	return true
}

func (l *lowerer) nextID() string {
	l.anonymous++
	return fmt.Sprintf("%s%d", anonymousPrefix, l.anonymous)
}

func sortedKeys[T any](m map[string]T) []string {
	return slices.Sorted(maps.Keys(m))
}

func (l *lowerer) finish() {
	l.program.Root = l.prune(l.root)
	for _, name := range sortedKeys(l.scopes) {
		l.program.Graphs = append(l.program.Graphs, l.prune(l.scopes[name]))
	}
	for _, name := range sortedKeys(l.enums) {
		l.program.Enums = append(l.program.Enums, ir.Enum{Name: name, Description: l.enums[name].Description, Members: l.enums[name].Members})
	}
	for _, path := range sortedKeys(l.variables) {
		if variable := l.variables[path]; variable.encoded != nil {
			l.program.Variables = append(l.program.Variables, ir.Variable{
				Path:        path,
				Description: variable.description,
				Type:        string(variable.valueType),
				Value:       variable.encoded,
			})
		}
	}
}

func (s *scope) reachable() map[string]bool {
	reachable := make(map[string]bool)
	var visit func(id string)
	visit = func(id string) {
		if reachable[id] {
			return
		}
		reachable[id] = true
		if sym, ok := s.nodes[id]; ok && sym.node != nil {
			for _, input := range sym.node.Inputs {
				visit(input.Node)
			}
		}
	}
	for _, id := range s.roots {
		visit(id)
	}
	for id, sym := range s.nodes {
		if sym.kind == parameterSymbol {
			visit(id)
		}
	}
	return reachable
}

func (l *lowerer) prune(s *scope) ir.Graph {
	reachable := s.reachable()
	graph := ir.Graph{Name: s.id}
	unread := "feeds no producer"
	if s.graph != nil {
		graph.Description = s.graph.Description
		unread = "feeds no result of graph " + s.id
	}
	for _, id := range sortedKeys(s.nodes) {
		sym := s.nodes[id]
		isVariable := sym.kind == variableSymbol || sym.kind == variableReadSymbol
		if !reachable[id] {
			if !isVariable && !s.used[id] && !strings.HasPrefix(id, anonymousPrefix) {
				l.warn(sym.position, "%s %s, so no node was created for it", id, unread)
			}
			continue
		}
		node := sym.node
		if isVariable {
			variable := sym
			if sym.kind == variableReadSymbol {
				variable = sym.target
			}
			node = &ir.Node{Kind: ir.VariableRead, Variable: variable.variablePath}
		}
		if node == nil {
			continue
		}
		node.ID, node.Position = id, sym.position
		graph.Nodes = append(graph.Nodes, node)
	}
	return graph
}
