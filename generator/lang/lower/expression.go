package lower

import (
	"fmt"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

// expected is the type the expression's reader wants, or "".
func (l *lowerer) lower(s *scope, e syntax.Expression, expected catalog.Type) operand {
	switch v := e.(type) {
	case *syntax.None:
		l.fail(v.Position, "none is only a branch of ?:, as in c ? part : none")
	case *syntax.Identifier:
		sym, declared := l.lookup(s, v.Name, v.Position)
		if !declared {
			l.fail(v.Position, "%s is not declared", v.Name)
		}
		return l.defaultOutput(v.Position, sym)
	case *syntax.Selector:
		return l.selector(s, v)
	case *syntax.Call:
		return l.defaultOutput(v.Position, l.inlineCall(s, v))
	}

	if value, ok := l.constant(s, e); ok {
		return constantOf(value)
	}

	switch v := e.(type) {
	case *syntax.Unary:
		return l.unary(s, v, expected)
	case *syntax.Binary:
		return l.binary(s, v, expected)
	case *syntax.FunctionCall:
		return l.function(s, v, expected)
	case *syntax.Conditional:
		return l.conditional(s, v, expected)
	case *syntax.Index:
		return l.index(s, v, expected)
	case *syntax.Slice:
		return l.slice(s, v, expected)
	case *syntax.Tuple:
		return l.tuple(s, v, expected)
	case *syntax.List:
		return l.listOf(s, v.Position, l.lowerAll(s, v.Elements, expected.Elem()), expected)
	}
	l.fail(e.Start(), "this value cannot be used here")
	return operand{}
}

func (l *lowerer) lowerAll(s *scope, expressions []syntax.Expression, expected catalog.Type) []operand {
	operands := make([]operand, len(expressions))
	for i, e := range expressions {
		operands[i] = l.lower(s, e, expected)
	}
	return operands
}

func (l *lowerer) selector(s *scope, v *syntax.Selector) operand {
	switch target := v.Target.(type) {
	case *syntax.Identifier:
		if sym, declared := l.lookup(s, target.Name, target.Position); declared {
			return l.namedOutput(v, sym)
		}
	case *syntax.Call:
		return l.namedOutput(v, l.inlineCall(s, target))
	}
	if member, ok := l.constant(s, v); ok {
		if !l.checkMembers(s, v) {
			panic(bailout{})
		}
		return constantOf(member)
	}
	whole := l.lower(s, v.Target, "")
	if whole.wire == nil {
		l.fail(v.Position, "cannot take .%s of this value", v.Field)
	}
	return l.fieldOf(s, v, whole)
}

func (l *lowerer) inlineCall(s *scope, call *syntax.Call) *symbol {
	if name := projectDeclaration(call); name != "" {
		l.fail(call.Position, "%s must be bound to a name at the top level", name)
	}
	id := l.nextID()
	sym := &symbol{scope: s, id: id, name: id, position: call.Position, expression: call}
	l.callNode(sym, call)
	return sym
}

// outputs resolves a symbol to the outputs of the node it names; a symbol that names a value has none.
func (l *lowerer) outputs(pos syntax.Position, sym *symbol, missing string) map[string]catalog.Output {
	l.resolve(sym)
	switch sym.kind {
	case constantSymbol, variableSymbol, variableReadSymbol, parameterSymbol, aliasSymbol:
		return nil
	case nodeSymbol:
		if sym.signature != nil {
			return sym.signature.Outputs
		}
		panic(bailout{})
	case resolving:
		l.fail(pos, "%s refers to itself through its own inputs", sym.name)
	case broken:
		panic(bailout{})
	}
	l.fail(pos, "%s has no %s", sym.name, missing)
	return nil
}

func (l *lowerer) defaultOutput(pos syntax.Position, sym *symbol) operand {
	outputs := l.outputs(pos, sym, "output to wire")
	switch sym.kind {
	case aliasSymbol:
		alias := sym.alias
		return operand{wire: &alias}
	case nodeSymbol:
	default:
		return wired(sym, valuePort, l.symbolType(sym))
	}

	port := outPort
	if strings.HasPrefix(sym.signature.Name, "parameter.") {
		port = valuePort
	}
	if _, ok := outputs[port]; !ok {
		named := catalog.PortNames(outputs)
		if len(named) != 1 {
			for i, name := range named {
				named[i] = sym.name + "." + name
			}
			l.fail(pos, "%s has several outputs; name one: %s", sym.name, strings.Join(named, ", "))
		}
		port, _ = catalog.Port(outputs, named[0])
	}
	return wired(sym, port, l.outputType(sym, outputs[port]))
}

func (l *lowerer) namedOutput(sel *syntax.Selector, sym *symbol) operand {
	outputs := l.outputs(sel.Position, sym, "ports")
	if sym.kind != nodeSymbol {
		whole := l.defaultOutput(sel.Position, sym)
		if sel.Field == valuePort && sym.kind != aliasSymbol {
			return whole
		}
		return l.fieldOf(sym.scope, sel, whole)
	}
	if port, ok := catalog.Port(outputs, sel.Field); ok {
		return wired(sym, port, l.outputType(sym, outputs[port]))
	}
	if _, hasOut := outputs[outPort]; hasOut || len(outputs) == 1 {
		if field, ok := l.field(sym.scope, sel.Position, l.defaultOutput(sym.position, sym), sel.Field); ok {
			return field
		}
	}
	l.fail(sel.Position, "%s has no output %s; it has %s", sym.name, sel.Field, strings.Join(catalog.PortNames(outputs), ", "))
	return operand{}
}

func (l *lowerer) field(s *scope, pos syntax.Position, of operand, name string) (operand, bool) {
	if of.wire == nil {
		return operand{}, false
	}
	for _, selectNode := range l.catalog.FieldSelectors(of.wire.typ.Elem()) {
		port, ok := catalog.Port(selectNode.Outputs, name)
		if !ok {
			continue
		}
		sym := l.anonymousNode(s, pos, selectNode)
		for input, in := range selectNode.Inputs {
			l.connect(sym, input, *of.wire, in)
		}
		typ := l.outputType(sym, selectNode.Outputs[port])
		if of.wire.typ.IsList() && !typ.IsList() {
			typ = typ.ListOf()
		}
		return wired(sym, port, typ), true
	}
	return operand{}, false
}

func (l *lowerer) fieldOf(s *scope, sel *syntax.Selector, of operand) operand {
	field, ok := l.field(s, sel.Position, of, sel.Field)
	switch {
	case ok:
	case of.wire != nil:
		l.fail(sel.Position, "a %s has no field %s", of.wire.typ, sel.Field)
	default:
		l.fail(sel.Position, "cannot take .%s of a constant", sel.Field)
	}
	return field
}

func (l *lowerer) tuple(s *scope, v *syntax.Tuple, expected catalog.Type) operand {
	size := len(v.Elements)
	shape := catalog.Shape{Vector: size}
	if wanted, ok := expected.Shape(); ok && wanted.Vector == size && !wanted.List {
		shape.Int = wanted.Int
	}
	name := fmt.Sprintf("vector%d.New[%s]", size, shape.Elem())
	if expected.Elem() == "quaternion.Quaternion" && size == 4 {
		name = "quaternion.New"
	}

	components := l.lowerAll(s, v.Elements, shape.Elem())
	for _, component := range components {
		shape.List = shape.List || l.typeOf(component).IsList()
	}
	return l.synthesize(s, v.Position, nodeCall{name: name, ports: []string{"X", "Y", "Z", "W"}[:size]}, expected, shape, components...)
}

func (l *lowerer) listOf(s *scope, pos syntax.Position, elements []operand, expected catalog.Type) operand {
	elementType := expected.Elem()
	if elementType == "" {
		elementType = wireType(elements...)
	}
	for _, element := range elements {
		if elementType == "" && element.constant != nil && element.constant.Kind == constant.Member {
			elementType = l.enumOf(*element.constant)
		}
	}
	ports := make([]string, len(elements))
	for i := range elements {
		if held := elements[i].constant; held != nil && elementType != "" {
			if _, err := l.encodeValue(elementType, *held); err != nil {
				l.fail(held.Position, "list item %d (%s) %v", i, elementType.Describe(), err)
			}
		}
		elements[i] = l.hold(s, elements[i], elementType)
		ports[i] = fmt.Sprintf("Elements.%d", i)
	}
	return l.synthesize(s, pos, nodeCall{name: "arrays.FromElements", ports: ports}, expected, catalog.Shape{}, elements...)
}

func (l *lowerer) anonymousNode(s *scope, pos syntax.Position, signature *catalog.Node) *symbol {
	id := l.nextID()
	sym := &symbol{
		scope:     s,
		kind:      nodeSymbol,
		id:        id,
		name:      id,
		position:  pos,
		signature: signature,
		node:      &ir.Node{Kind: ir.Call, NodeType: signature.Type},
	}
	s.nodes[id] = sym
	return sym
}
