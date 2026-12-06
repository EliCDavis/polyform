package lower

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

type argumentForm int

const (
	anyForm argumentForm = iota
	text
	flag
	list
	mapping
)

var formExamples = map[argumentForm]string{
	text:    `a string like "..."`,
	flag:    "true or false",
	list:    "a list like [...]",
	mapping: "a map like {variable: value}",
}

func (f argumentForm) accepts(e syntax.Expression) bool {
	ok := true
	switch f {
	case text:
		_, ok = e.(*syntax.StringLiteral)
	case flag:
		_, ok = e.(*syntax.BoolLiteral)
	case list:
		_, ok = e.(*syntax.List)
	case mapping:
		_, ok = e.(*syntax.Map)
	}
	return ok
}

type argumentSpec struct {
	name     string
	form     argumentForm
	optional bool
}

// A declaration whose kind is unresolved cannot be bound to a name.
type declaration struct {
	kind      symbolKind
	arguments []argumentSpec
}

var declarations = map[string]declaration{
	"Variable":      {variableSymbol, []argumentSpec{{name: "Name", form: text}, {name: "Description", form: text, optional: true}, {name: "Value"}}},
	"VariableGroup": {groupSymbol, []argumentSpec{{name: "Name", form: text}, {name: "Variables", form: list}}},
	"Producer":      {producerSymbol, []argumentSpec{{name: "Name", form: text}, {name: "Manifest"}}},
	"Profile":       {profileSymbol, []argumentSpec{{name: "Name", form: text}, {name: "Values", form: mapping, optional: true}, {name: "Default", form: flag, optional: true}}},
	"VariantSet":    {variantSetSymbol, []argumentSpec{{name: "Name", form: text}, {name: "Dimensions", form: list}}},
	"Range":         {arguments: []argumentSpec{{name: "Variable"}, {name: "Min"}, {name: "Max"}, {name: "Samples"}}},
	"Discrete":      {arguments: []argumentSpec{{name: "Variable"}, {name: "Values"}}},
}

func projectDeclaration(call *syntax.Call) string {
	if name, ok := call.Function.(*syntax.Identifier); ok && len(call.TypeArguments) == 0 && declarations[name.Name].arguments != nil {
		return name.Name
	}
	return ""
}

type arguments map[string]syntax.Argument

func (a arguments) text(name string) string {
	if text, ok := a[name].Value.(*syntax.StringLiteral); ok {
		return text.Value
	}
	return ""
}

func (l *lowerer) arguments(call *syntax.Call) (given arguments, ok bool) {
	what := projectDeclaration(call)
	given = make(arguments, len(call.Arguments))
	for _, a := range call.Arguments {
		given[a.Name] = a
	}

	ok = true
	var allowed []string
	for _, spec := range declarations[what].arguments {
		allowed = append(allowed, spec.name)
		argument, present := given[spec.name]
		switch {
		case !present && !spec.optional:
			l.report(call.Position, "%s needs %s:", what, spec.name)
			ok = false
		case present && !spec.form.accepts(argument.Value):
			l.report(argument.Position, "%s %s must be %s", what, spec.name, formExamples[spec.form])
			ok = false
		}
	}
	for _, a := range call.Arguments {
		if !slices.Contains(allowed, a.Name) {
			l.report(a.Position, "%s has no argument %s; it takes %s", what, a.Name, strings.Join(allowed, ", "))
		}
	}
	return given, ok
}

func (l *lowerer) declareProject(sym *symbol, call *syntax.Call) bool {
	what := projectDeclaration(call)
	switch {
	case what == "":
		return false
	case sym.scope != l.root:
		l.fail(call.Position, "%s belongs at the top level, not inside graph %s", what, sym.scope.id)
	case declarations[what].kind == unresolved:
		l.fail(call.Position, "%s only belongs inside VariantSet(Dimensions: [...])", what)
	}
	sym.kind = declarations[what].kind
	given, ok := l.arguments(call)
	if !ok {
		return true
	}
	sym.given, sym.label = given, given.text("Name")
	switch sym.kind {
	case variableSymbol:
		l.declareVariable(sym)
	case groupSymbol:
		l.declareVariableGroup(sym)
	case producerSymbol:
		l.declareProducer(sym)
	}
	return true
}

// declared lists the top-level declarations of a kind whose arguments were well formed.
func (l *lowerer) declared(kind symbolKind) []*symbol {
	var symbols []*symbol
	for _, name := range l.root.order {
		if sym := l.root.symbols[name]; sym.kind == kind && sym.given != nil {
			symbols = append(symbols, sym)
		}
	}
	return symbols
}

func (l *lowerer) unique(what string, sym *symbol) bool {
	key := what + " " + sym.label
	if l.labels[key] {
		l.report(sym.given["Name"].Position, "%s %q is declared twice", what, sym.label)
		return false
	}
	l.labels[key] = true
	return true
}

func (l *lowerer) declareProducer(sym *symbol) {
	manifest := sym.given["Manifest"]
	from := l.lower(l.root, manifest.Value, "")
	if from.wire == nil {
		l.fail(manifest.Position, "Producer %q needs a node's output for Manifest", sym.label)
	}
	if l.unique("producer", sym) {
		l.program.Producers = append(l.program.Producers, ir.Producer{Name: sym.label, Node: from.wire.node, Port: from.wire.port})
		l.root.roots = append(l.root.roots, from.wire.node)
	}
}

func (l *lowerer) declareVariable(sym *symbol) {
	l.root.nodes[sym.id] = sym
	sym.description = sym.given.text("Description")
	if strings.Contains(sym.label, "/") {
		l.report(sym.given["Name"].Position, "group variables with VariableGroup instead of a / in the name")
	}
	value, ok := l.constant(l.root, sym.given["Value"].Value)
	if !ok {
		l.report(sym.given["Value"].Position, "Variable %q needs a literal Value", sym.label)
		return
	}
	if value.Kind != constant.Member || l.checkMember(value) {
		sym.value = value
	}
}

func (l *lowerer) declareVariableGroup(sym *symbol) {
	for _, element := range sym.given["Variables"].Value.(*syntax.List).Elements {
		named, ok := element.(*syntax.Identifier)
		if !ok {
			l.report(element.Start(), "VariableGroup lists variables and groups by name")
			continue
		}
		member, ok := l.root.symbols[named.Name]
		if !ok {
			l.report(named.Position, "%s is not declared", named.Name)
			continue
		}
		l.resolve(member)
		switch {
		case member.kind != variableSymbol && member.kind != groupSymbol:
			l.report(named.Position, "%s is not a Variable or VariableGroup", named.Name)
		case member.parent != nil:
			l.report(named.Position, "%s is already in group %s", named.Name, member.parent.name)
		default:
			member.parent = sym
		}
	}
}

func (l *lowerer) assignVariablePaths() {
	for _, sym := range l.declared(variableSymbol) {
		if sym.label == "" {
			continue
		}
		path := sym.label
		visited := map[*symbol]bool{sym: true}
		group := sym.parent
		for ; group != nil && !visited[group]; group = group.parent {
			visited[group] = true
			path = group.label + "/" + path
		}
		if group != nil {
			l.report(sym.position, "the groups holding %s contain each other", sym.name)
			continue
		}
		if previous, taken := l.variables[path]; taken {
			l.report(sym.position, "variable %q is already declared by %s", path, previous.name)
			continue
		}
		l.variables[path] = sym
		sym.variablePath = path
	}
}

// variableNamed returns nil for a variable whose own declaration already failed.
func (l *lowerer) variableNamed(e syntax.Expression) *symbol {
	named, ok := e.(*syntax.Identifier)
	if !ok {
		l.report(e.Start(), "name a Variable here")
		return nil
	}
	sym, ok := l.root.symbols[named.Name]
	if !ok {
		l.report(named.Position, "%s is not declared", named.Name)
		return nil
	}
	if sym.kind != variableSymbol {
		l.report(named.Position, "%s is not a Variable", named.Name)
		return nil
	}
	if sym.variablePath == "" || sym.valueType == "" {
		return nil
	}
	return sym
}

func (l *lowerer) declareProfiles() {
	var defaulted *symbol
	for _, sym := range l.declared(profileSymbol) {
		if !l.unique("profile", sym) {
			continue
		}
		values := make(map[string]json.RawMessage)
		if entries, ok := sym.given["Values"].Value.(*syntax.Map); ok {
			for _, entry := range entries.Entries {
				variable := l.variableNamed(&syntax.Identifier{Position: entry.Position, Name: entry.Key})
				if variable == nil {
					continue
				}
				encoded, err := l.encode(variable.valueType, entry.Value)
				if err != nil {
					l.report(entry.Value.Start(), "%s (%s) %v", entry.Key, variable.valueType, err)
					continue
				}
				values[variable.variablePath] = encoded
			}
		}
		l.program.Profiles = append(l.program.Profiles, ir.Profile{Name: sym.label, Values: values})

		isDefault, _ := sym.given["Default"].Value.(*syntax.BoolLiteral)
		switch {
		case isDefault == nil || !isDefault.Value:
		case defaulted != nil:
			l.report(sym.given["Default"].Position, "only one profile can be Default; %s already is", defaulted.name)
		default:
			defaulted = sym
			for path, value := range values {
				l.variables[path].encoded = value
			}
		}
	}
}

var rangeKinds = map[catalog.Type]string{
	"float64":                 "numericRange",
	"norm.UFloat64":           "numericRange",
	"norm.SFloat64":           "numericRange",
	"int":                     "intRange",
	"vector2.Vector[float64]": "vector2Range",
	"vector3.Vector[float64]": "vector3Range",
	"vector2.Vector[int]":     "vector2IntRange",
	"vector3.Vector[int]":     "vector3IntRange",
}

func (l *lowerer) declareVariantSets() {
	for _, sym := range l.declared(variantSetSymbol) {
		if !l.unique("variant set", sym) {
			continue
		}
		set := ir.VariantSet{Name: sym.label}
		for _, element := range sym.given["Dimensions"].Value.(*syntax.List).Elements {
			call, ok := element.(*syntax.Call)
			if !ok || projectDeclaration(call) != "Range" && projectDeclaration(call) != "Discrete" {
				l.report(element.Start(), "a dimension is Range(...) or Discrete(...)")
				continue
			}
			dimension, ok := l.dimension(call)
			if !ok {
				continue
			}
			if slices.ContainsFunc(set.Dimensions, func(d ir.Dimension) bool { return d.Variable == dimension.Variable }) {
				l.report(call.Position, "variable %q has two dimensions in this set", dimension.Variable)
				continue
			}
			set.Dimensions = append(set.Dimensions, dimension)
		}
		l.program.VariantSets = append(l.program.VariantSets, set)
	}
}

func (l *lowerer) dimension(call *syntax.Call) (ir.Dimension, bool) {
	kind := projectDeclaration(call)
	given, complete := l.arguments(call)
	if !complete {
		return ir.Dimension{}, false
	}
	variable := l.variableNamed(given["Variable"].Value)
	if variable == nil {
		return ir.Dimension{}, false
	}
	encode := func(name string, typ catalog.Type) json.RawMessage {
		data, err := l.encode(typ, given[name].Value)
		if err != nil {
			l.report(given[name].Position, "%s %s (%s) %v", kind, name, typ, err)
			complete = false
		}
		return data
	}

	dimension := ir.Dimension{Variable: variable.variablePath, Kind: "discrete"}
	if kind == "Discrete" {
		dimension.Values = encode("Values", variable.valueType.ListOf())
		return dimension, complete
	}
	rangeKind, ranged := rangeKinds[variable.valueType]
	if !ranged {
		l.report(call.Position, "Range does not cover a %s variable; use Discrete", variable.valueType)
		return dimension, false
	}
	dimension.Kind = rangeKind
	dimension.Min = encode("Min", variable.valueType)
	dimension.Max = encode("Max", variable.valueType)
	dimension.Samples = encode("Samples", "int")
	return dimension, complete
}
