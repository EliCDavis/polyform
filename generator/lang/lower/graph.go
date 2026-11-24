package lower

import (
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/ir"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func (l *lowerer) portType(t syntax.Type) (registered string, typ catalog.Type, ok bool) {
	if t.Lists > 0 {
		element := t
		element.Lists--
		registered, typ, ok = l.portType(element)
		return "[]" + registered, typ.ListOf(), ok
	}
	if _, isEnum := l.enums[t.Name]; isEnum && len(t.Arguments) == 0 {
		return catalog.GraphEnum + t.Name, catalog.Type(catalog.GraphEnum + t.Name), true
	}
	registered, ok = l.catalog.RegisteredPortType(t.String())
	return registered, catalog.Type(t.String()), ok
}

func (l *lowerer) lowerGraph(name string) {
	if _, done := l.scopes[name]; done {
		return
	}
	graph := l.graphs[name]
	s := newScope(name, graph)
	l.scopes[name] = s
	l.lowering[name] = true
	defer delete(l.lowering, name)

	declared := make(map[string]syntax.Position)
	declare := func(declaring string, pos syntax.Position) bool {
		l.checkNotReserved(declaring, pos)
		if previous, taken := declared[declaring]; taken {
			l.report(pos, "%s is already declared at %s in graph %s", declaring, previous, name)
			return false
		}
		declared[declaring] = pos
		return true
	}

	for i := range graph.Parameters {
		if parameter := &graph.Parameters[i]; declare(parameter.Name, parameter.Position) {
			l.declareParameter(s, parameter)
		}
	}
	isResult := make(map[string]bool)
	for _, result := range graph.Results {
		isResult[result.Name] = declare(result.Name, result.Position) || isResult[result.Name]
	}
	assigned := make(map[string]*syntax.Assign)
	for _, statement := range graph.Body {
		switch st := statement.(type) {
		case *syntax.Binding:
			if declare(st.Name, st.Position) {
				l.declareBinding(s, st)
			}
		case *syntax.Assign:
			if previous, ok := assigned[st.Name]; ok {
				l.report(st.Position, "result %s is already assigned at %s", st.Name, previous.Position)
			} else if isResult[st.Name] {
				assigned[st.Name] = st
			} else {
				l.report(st.Position, "graph %s has no result %s; declare it in the result list", name, st.Name)
			}
		}
	}

	for _, result := range graph.Results {
		if assign, ok := assigned[result.Name]; ok {
			_, typ, _ := l.portType(result.Type)
			expected := typ.Constant()
			if expected == "" {
				expected = typ.ListConstant()
			}
			s.symbols[result.Name] = &symbol{scope: s, id: l.nextID(), name: result.Name, position: assign.Position, expression: assign.Value, expected: expected}
		}
	}
	for _, binding := range s.order {
		l.resolve(s.symbols[binding])
	}

	for _, result := range graph.Results {
		assign, ok := assigned[result.Name]
		if !ok {
			if isResult[result.Name] {
				l.report(result.Position, "graph %s never assigns result %s", name, result.Name)
			}
			continue
		}
		registered, typ, ok := l.portType(result.Type)
		if !ok {
			l.report(result.Type.Position, "unknown type %s", result.Type)
		}
		l.attempt(func() {
			value := l.lower(s, &syntax.Identifier{Position: assign.Position, Name: result.Name}, typ.Constant())
			out := &symbol{
				scope:    s,
				kind:     nodeSymbol,
				id:       result.Name,
				name:     result.Name,
				position: assign.Position,
				node:     &ir.Node{Kind: ir.Result, Name: result.Name, PortType: registered},
			}
			out.node.Connect(valuePort, ir.Ref{Node: value.wire.node, Port: value.wire.port})
			s.nodes[result.Name] = out
			s.roots = append(s.roots, result.Name)
		})
	}
}

func (l *lowerer) declareParameter(s *scope, parameter *syntax.Parameter) {
	registered, typ, ok := l.portType(parameter.Type)
	if !ok {
		l.report(parameter.Type.Position, "unknown type %s", parameter.Type)
	}
	sym := &symbol{
		scope:     s,
		kind:      parameterSymbol,
		id:        parameter.Name,
		name:      parameter.Name,
		position:  parameter.Position,
		valueType: typ,
		node:      &ir.Node{Kind: ir.Parameter, Name: parameter.Name, PortType: registered},
	}
	s.symbols[parameter.Name] = sym
	s.nodes[parameter.Name] = sym
	if parameter.Default == nil {
		return
	}

	value, isConstant := l.fold(s, parameter.Default)
	if shared, ok := parameter.Default.(*syntax.Identifier); ok && l.root.symbols[shared.Name] != nil {
		outer := l.root.symbols[shared.Name]
		l.resolve(outer)
		if outer.kind != constantSymbol {
			l.report(shared.Position, "the default for %s must be a constant, and %s is not one", parameter.Name, shared.Name)
			return
		}
		l.root.used[shared.Name] = true
		value, isConstant = outer.value, true
	}

	if !typ.IsList() {
		data, err := constant.Encode(typ.Constant(), value)
		if err != nil {
			l.report(parameter.Default.Start(), "default for %s (%s) %v", parameter.Name, parameter.Type, err)
			return
		}
		sym.node.SetLiteral(defaultPort, data)
		return
	}
	l.attempt(func() {
		var held operand
		if _, isList := parameter.Default.(*syntax.List); isConstant {
			held = l.anonymousConstant(s, value, typ)
		} else if isList {
			held = l.lower(s, parameter.Default, typ)
		} else {
			l.fail(parameter.Default.Start(), "default for %s (%s) needs a list like [...]", parameter.Name, parameter.Type)
		}
		sym.node.Connect(defaultPort, ir.Ref{Node: held.wire.node, Port: held.wire.port})
	})
}

func (l *lowerer) callGraph(sym *symbol, graph *syntax.Graph, call *syntax.Call) {
	if l.lowering[graph.Name] {
		l.fail(call.Position, "graph %s calls itself, directly or through another graph", graph.Name)
	}
	l.lowerGraph(graph.Name)

	signature := &catalog.Node{Inputs: make(map[string]catalog.Input), Outputs: make(map[string]catalog.Output)}
	iterated := make(map[string]bool)
	for _, parameter := range graph.Parameters {
		_, typ, _ := l.portType(parameter.Type)
		if call.ForEach && parameter.Each {
			typ = typ.ListOf()
			iterated[parameter.Name] = true
		}
		signature.Inputs[parameter.Name] = catalog.InputOf(typ)
	}
	for _, result := range graph.Results {
		_, typ, _ := l.portType(result.Type)
		if call.ForEach {
			typ = typ.ListOf()
		}
		signature.Outputs[result.Name] = catalog.Output{Type: typ}
	}
	if call.ForEach && len(iterated) == 0 {
		l.report(call.Position, "foreach %s needs a parameter marked each to iterate over", graph.Name)
	}

	sym.signature = signature
	sym.node = &ir.Node{Kind: ir.GraphCall, Graph: graph.Name, Each: call.ForEach}
	for _, argument := range call.Arguments {
		if iterated[argument.Name] {
			l.checkIterated(sym.scope, argument)
		}
	}
	l.wireArguments(sym, graph.Name, call)
}

func (l *lowerer) checkIterated(s *scope, argument syntax.Argument) {
	switch v := argument.Value.(type) {
	case *syntax.List:
	case *syntax.Identifier:
		sym, ok := s.symbols[v.Name]
		if !ok {
			return
		}
		l.resolve(sym)
		if typ := l.symbolType(sym); typ != "" && !typ.IsList() && sym.kind != nodeSymbol && sym.kind != aliasSymbol {
			l.report(argument.Position, "each parameter %s needs a list, and %s is a %s", argument.Name, v.Name, typ)
		}
	default:
		if _, isConstant := l.constant(s, argument.Value); isConstant {
			l.report(argument.Position, "each parameter %s needs a list", argument.Name)
		}
	}
}
