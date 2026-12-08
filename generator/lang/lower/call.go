package lower

import (
	"fmt"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func calleeName(call *syntax.Call) string {
	var name string
	switch function := call.Function.(type) {
	case *syntax.Identifier:
		name = function.Name
	case *syntax.Selector:
		pkg, ok := function.Target.(*syntax.Identifier)
		if !ok {
			return ""
		}
		name = pkg.Name + "." + function.Field
	default:
		return ""
	}
	if len(call.TypeArguments) > 0 {
		arguments := make([]string, len(call.TypeArguments))
		for i, t := range call.TypeArguments {
			arguments[i] = t.String()
		}
		name += "[" + strings.Join(arguments, ",") + "]"
	}
	return name
}

func (l *lowerer) callNode(sym *symbol, call *syntax.Call) {
	sym.kind = resolving
	defer func() {
		if sym.kind == resolving {
			sym.kind = nodeSymbol
		}
	}()
	sym.scope.nodes[sym.id] = sym

	name := calleeName(call)
	if name == "" {
		l.fail(call.Position, "only a node type, graph or builtin can be called")
	}
	if graph, ok := l.graphs[name]; ok {
		l.callGraph(sym, graph, call)
		return
	}
	if call.ForEach {
		l.fail(call.Position, "foreach only applies to graph calls; %s is a node type", name)
	}
	if strings.HasPrefix(name, "enum.Members[") && len(call.TypeArguments) == 1 {
		if enum := call.TypeArguments[0].String(); l.enums[enum] != nil {
			sym.signature = &catalog.Node{Outputs: map[string]catalog.Output{"Members": {Type: catalog.Type(catalog.GraphEnum + enum).ListOf()}}}
			sym.node = &ir.Node{Kind: ir.EnumMembers, Enum: enum}
			if len(call.Arguments) > 0 {
				l.report(call.Position, "%s takes no arguments", name)
			}
			return
		}
	}

	signature, found := l.catalog.Node(name)
	switch {
	case found && signature == nil:
		l.fail(call.Position, "%s is not a node", name)
	case !found && len(l.catalog.Ambiguous(name)) > 0:
		l.fail(call.Position, "%s names more than one node type: %s", name, strings.Join(l.catalog.Ambiguous(name), ", "))
	case !found:
		message := "unknown node type " + name
		if suggestions := l.catalog.Suggest(name); len(suggestions) > 0 {
			message += "; did you mean " + strings.Join(suggestions, ", ")
		}
		l.fail(call.Position, "%s", message)
	}
	sym.signature = signature
	sym.node = &ir.Node{Kind: ir.Call, NodeType: signature.Type}
	l.wireArguments(sym, name, call)
}

func (l *lowerer) wireArguments(sym *symbol, name string, call *syntax.Call) {
	type deferred struct {
		argument syntax.Argument
		port     string
		value    constant.Value
	}
	var constants []deferred

	inputs := sym.signature.Inputs
	for _, argument := range call.Arguments {
		port, ok := catalog.Port(inputs, argument.Name)
		if !ok {
			l.report(argument.Position, "%s has no input %s; it has %s", name, argument.Name, strings.Join(catalog.PortNames(inputs), ", "))
			continue
		}
		input := inputs[port]
		if input.Dynamic && !input.Variadic {
			// A constant on a dynamic port takes the type the wired arguments settle.
			if value, isConstant := l.constant(sym.scope, argument.Value); isConstant {
				if l.checkMembers(sym.scope, argument.Value) {
					constants = append(constants, deferred{argument, port, value})
				}
				continue
			}
		}
		l.attempt(func() {
			if input.Variadic {
				l.wireVariadic(sym, port, argument, input)
			} else {
				l.wire(sym, name, port, argument, input)
			}
		})
	}

	for _, d := range constants {
		input := inputs[d.port]
		listPrefix, variable := input.Type.Variable()
		typ := l.constantType(d.value)
		if bound, ok := sym.typeArguments[variable]; ok {
			typ = catalog.Type(listPrefix + bound)
		}
		held := typ.Constant()
		if held == "" {
			held = typ.ListConstant()
		}
		if held == "" {
			l.report(d.value.Position, "%s.%s takes no literal until something wired to %s settles its type", name, d.argument.Name, variable)
			continue
		}
		l.connect(sym, d.port, *l.anonymousConstant(sym.scope, d.value, held).wire, input)
	}
}

func (l *lowerer) wireVariadic(sym *symbol, port string, argument syntax.Argument, input catalog.Input) {
	elements := []syntax.Expression{argument.Value}
	if list, ok := argument.Value.(*syntax.List); ok {
		// A port whose every wire carries a list takes a constant list as one wire.
		if _, isConstant := l.constant(sym.scope, list); !isConstant || !input.Type.IsList() {
			elements = list.Elements
		}
	}
	expected := input.Constant
	if input.Dynamic {
		listPrefix, variable := input.Type.Variable()
		expected = ""
		if bound, ok := sym.typeArguments[variable]; ok {
			expected = catalog.Type(listPrefix + bound).Constant()
		}
	}
	for i, element := range elements {
		l.attempt(func() {
			op := l.hold(sym.scope, l.lower(sym.scope, element, expected), expected)
			l.connect(sym, fmt.Sprintf("%s.%d", port, i), *op.wire, input)
		})
	}
}

func (l *lowerer) wire(sym *symbol, nodeName, port string, argument syntax.Argument, input catalog.Input) {
	label := nodeName + "." + argument.Name
	expected := input.Constant
	if list, ok := argument.Value.(*syntax.List); ok {
		if _, isConstant := l.constant(sym.scope, list); !isConstant {
			expected = input.ListConstant
		}
	}
	if input.Dynamic {
		expected = ""
	}

	op := l.lower(sym.scope, argument.Value, expected)
	if op.constant != nil && (op.constant.Kind == constant.List || expected == "") {
		if input.ListConstant == "" {
			l.fail(argument.Value.Start(), "%s (%s) takes no literal; wire a node into it", label, input.Type)
		}
		op = l.anonymousConstant(sym.scope, *op.constant, input.ListConstant)
	}
	if op.constant != nil {
		data, err := l.encodeValue(expected, *op.constant)
		if err != nil {
			l.fail(argument.Value.Start(), "%s (%s) %v", label, expected, err)
		}
		sym.node.SetLiteral(port, data)
		return
	}
	if held := op.wire.source; held != nil && !input.Dynamic {
		if held.kind == variableReadSymbol {
			held = held.target
		}
		if err := l.memberFits(input.Type, held.value); err != nil {
			l.fail(argument.Value.Start(), "%s (%s) %v", label, input.Type, err)
		}
	}
	takesOne := !input.Type.IsList() && !input.Dynamic && !input.Lifts && input.Type != catalog.Any && input.Type != ""
	if op.wire.typ.IsList() && takesOne {
		l.fail(argument.Value.Start(), "%s takes one %s, and this is a list; call a graph with foreach to run it per element", label, input.Type)
	}
	l.connect(sym, port, *op.wire, input)
}

func (l *lowerer) connect(to *symbol, port string, from wire, input catalog.Input) {
	to.node.Connect(port, ir.Ref{Node: from.node, Port: from.port})
	if input.Dynamic {
		listPrefix, variable := input.Type.Variable()
		bound, matches := strings.CutPrefix(string(from.typ), listPrefix)
		if _, taken := to.typeArguments[variable]; matches && bound != "" && !taken {
			if to.typeArguments == nil {
				to.typeArguments = make(map[string]string)
			}
			to.typeArguments[variable] = bound
		}
	}
	if from.typ.IsList() && !input.Type.IsList() && input.Lifts {
		to.lifted = true
	}

	holder := from.source
	if holder != nil && holder.kind == variableReadSymbol {
		holder = holder.target
	}
	if input.Dynamic || holder == nil || holder.kind != constantSymbol && holder.kind != variableSymbol {
		return
	}
	if held := input.Constant; held != "" {
		holder.consumers = append(holder.consumers, held)
	} else if held := input.ListConstant; held != "" {
		holder.consumers = append(holder.consumers, held)
	}
}

func (l *lowerer) outputType(sym *symbol, output catalog.Output) catalog.Type {
	if output.Lifts && sym.lifted && !output.Type.IsList() {
		return output.Type.ListOf()
	}
	if !output.Dynamic {
		return output.Type
	}
	listPrefix, variable := output.Type.Variable()
	if bound, ok := sym.typeArguments[variable]; ok {
		return catalog.Type(listPrefix + bound)
	}
	return output.Type
}

type nodeCall struct {
	name string
	// ports takes one input per argument; nil spreads them over the node's one input.
	ports []string
	// output is picked by the expected type when empty.
	output string
}

func (c nodeCall) of(element catalog.Type) nodeCall {
	c.name = fmt.Sprintf("%s[%s]", c.name, element)
	return c
}

func (l *lowerer) synthesize(s *scope, pos syntax.Position, call nodeCall, expected catalog.Type, shape catalog.Shape, arguments ...operand) operand {
	signature, _ := l.catalog.Node(call.name)
	if signature == nil {
		l.fail(pos, "no %s node is registered for this expression", call.name)
	}
	sym := l.anonymousNode(s, pos, signature)

	ports := call.ports
	if ports == nil {
		spread := ""
		for _, port := range sortedKeys(signature.Inputs) {
			if spread == "" && (signature.Inputs[port].Variadic || len(signature.Inputs) == 1) {
				spread = port
			}
		}
		if spread == "" {
			l.fail(pos, "%s has no input to take these values", call.name)
		}
		ports = make([]string, len(arguments))
		for i := range arguments {
			ports[i] = spread
			if signature.Inputs[spread].Variadic {
				ports[i] = fmt.Sprintf("%s.%d", spread, i)
			}
		}
	}

	for i, argument := range arguments {
		portName, _, _ := strings.Cut(ports[i], ".")
		input, ok := signature.Inputs[portName]
		if !ok {
			l.fail(pos, "%s has no input %s", call.name, portName)
		}
		if argument.constant != nil {
			held := input.Constant
			if argument.constant.Kind == constant.List && !held.IsList() {
				held = held.ListOf()
			}
			if !input.Variadic && !held.IsList() {
				data, err := l.encodeValue(held, *argument.constant)
				if err != nil {
					l.fail(argument.constant.Position, "%s %s (%s) %v", call.name, portName, held, err)
				}
				sym.node.SetLiteral(ports[i], data)
				continue
			}
			argument = l.anonymousConstant(s, *argument.constant, held)
		}
		l.connect(sym, ports[i], *argument.wire, input)
	}

	port := call.output
	if port == "" {
		port = pickOutput(signature.Outputs, expected, shape)
	}
	output, ok := signature.Outputs[port]
	if !ok {
		l.fail(pos, "%s has no output to read", call.name)
	}
	typ := l.outputType(sym, output)
	if shape.List && !typ.IsList() {
		typ = typ.ListOf()
	}
	return wired(sym, port, typ)
}

func pickOutput(outputs map[string]catalog.Output, expected catalog.Type, shape catalog.Shape) string {
	if _, ok := outputs[outPort]; ok {
		return outPort
	}
	wantInt := shape.Int
	if wanted, ok := expected.Shape(); ok {
		wantInt = wanted.Int
	}
	for _, port := range sortedKeys(outputs) {
		got, ok := outputs[port].Type.Shape()
		if ok && got.Int == wantInt && got.Vector == shape.Vector {
			return port
		}
	}
	return ""
}

func (l *lowerer) anonymousConstant(s *scope, value constant.Value, typ catalog.Type) operand {
	if !value.Storable() {
		elements := make([]operand, len(value.Elements))
		for i, element := range value.Elements {
			elements[i] = constantOf(element)
		}
		return l.listOf(s, value.Position, elements, typ)
	}
	id := l.nextID()
	sym := &symbol{scope: s, id: id, name: id, position: value.Position}
	l.bindConstant(sym, value)
	sym.valueType = typ
	return wired(sym, valuePort, typ)
}

func (l *lowerer) hold(s *scope, op operand, typ catalog.Type) operand {
	if op.constant == nil {
		return op
	}
	if typ == "" {
		typ = l.constantType(*op.constant)
	}
	return l.anonymousConstant(s, *op.constant, typ)
}

func wireType(operands ...operand) catalog.Type {
	for _, op := range operands {
		if op.wire != nil {
			return op.wire.typ
		}
	}
	return ""
}
