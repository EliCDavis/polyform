package lower

import (
	"path/filepath"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func (l *lowerer) resolve(sym *symbol) {
	if sym.kind != unresolved {
		return
	}
	sym.kind = resolving
	if !l.attempt(func() { l.bind(sym) }) {
		sym.kind = broken
	}
}

func (l *lowerer) bind(sym *symbol) {
	if sym.embed != "" {
		l.bindEmbed(sym)
		return
	}
	if call, ok := sym.expression.(*syntax.Call); ok {
		if !l.declareProject(sym, call) {
			l.callNode(sym, call)
		}
		return
	}
	if value, ok := l.constant(sym.scope, sym.expression); ok {
		if !l.checkMembers(sym.scope, sym.expression) {
			panic(bailout{})
		}
		l.bindConstant(sym, value)
		return
	}
	if _, isMap := sym.expression.(*syntax.Map); isMap {
		l.fail(sym.expression.Start(), "%s: this value cannot be bound", sym.name)
	}

	op := l.lower(sym.scope, sym.expression, sym.expected)
	if op.constant != nil {
		l.bindConstant(sym, *op.constant)
		return
	}
	l.adopt(sym, op.wire)
	sym.kind, sym.alias = aliasSymbol, *op.wire
}

func (l *lowerer) adopt(sym *symbol, w *wire) {
	node := w.source
	if node == nil || node.kind != nodeSymbol || node.scope != sym.scope || node.id != w.node || !strings.HasPrefix(node.id, anonymousPrefix) {
		return
	}
	delete(sym.scope.nodes, node.id)
	node.id, node.name, node.position, node.description = sym.id, sym.id, sym.position, sym.description
	sym.scope.nodes[sym.id] = node
	w.node = sym.id
}

func (l *lowerer) bindConstant(sym *symbol, value constant.Value) {
	sym.kind = constantSymbol
	sym.value = value
	if sym.expected != "" {
		sym.valueType = sym.expected
	}
	sym.scope.nodes[sym.id] = sym
}

func (l *lowerer) bindEmbed(sym *symbol) {
	call, ok := sym.expression.(*syntax.Call)
	if !ok {
		l.fail(sym.position, "//pf:embed needs %s := parameter.File() or parameter.Image()", sym.name)
	}
	l.callNode(sym, call)
	if sym.signature.Name != "parameter.File" && sym.signature.Name != "parameter.Image" {
		l.report(call.Position, "//pf:embed only loads into parameter.File or parameter.Image")
		return
	}
	data, err := l.options.ReadFile(filepath.Join(directory(l.options.Path), filepath.FromSlash(sym.embed)))
	if err != nil {
		l.report(sym.position, "//pf:embed %s: %v", sym.embed, err)
		return
	}
	sym.node.Name = sym.name
	sym.node.Embed = data
}

func (l *lowerer) lookup(s *scope, name string, pos syntax.Position) (sym *symbol, declared bool) {
	if sym, ok := s.symbols[name]; ok {
		return sym, true
	}
	if s.rootCopies != nil {
		return l.lookup(s.rootCopies, name, pos)
	}
	outer, ok := l.root.symbols[name]
	if s == l.root || !ok {
		return nil, false
	}
	l.resolve(outer)

	id := name
	if _, hidden := s.locals[name]; hidden {
		id = l.nextID()
	}
	copied := &symbol{scope: s, id: id, name: name, position: pos, description: outer.description}
	switch {
	case outer.kind == constantSymbol:
		l.root.used[name] = true
		l.bindConstant(copied, outer.value)
	case outer.kind == aliasSymbol && l.isRootConstant(name, map[string]bool{}):
		l.root.used[name] = true
		copied.expression, copied.expected = outer.expression, outer.expected
		s.symbols[name] = copied
		l.resolve(copied)
	case outer.kind == variableSymbol:
		copied.description = ""
		copied.kind, copied.target = variableReadSymbol, outer
		s.nodes[id] = copied
		l.warn(pos, "graph %s reads variable %s directly; take it as a parameter so the graph stays reusable", s.id, name)
	default:
		l.fail(pos, "graph %s cannot see %s; only constants are shared, so pass it in as a parameter", s.id, name)
	}
	s.symbols[name] = copied
	return copied, true
}

func (l *lowerer) isRootConstant(name string, visiting map[string]bool) bool {
	sym, ok := l.root.symbols[name]
	if !ok || visiting[name] {
		return false
	}
	l.resolve(sym)
	if sym.kind == constantSymbol {
		return true
	}
	visiting[name] = true
	defer delete(visiting, name)
	return sym.kind == aliasSymbol && l.readsOnlyConstants(sym.expression, func(read string) bool {
		return l.isRootConstant(read, visiting)
	})
}

func (l *lowerer) readsOnlyConstants(e syntax.Expression, isConstant func(name string) bool) bool {
	all := func(expressions ...syntax.Expression) bool {
		for _, e := range expressions {
			if e != nil && !l.readsOnlyConstants(e, isConstant) {
				return false
			}
		}
		return true
	}
	switch v := e.(type) {
	case *syntax.IntLiteral, *syntax.FloatLiteral, *syntax.StringLiteral, *syntax.ColorLiteral, *syntax.BoolLiteral:
		return true
	case *syntax.Identifier:
		return isConstant(v.Name)
	case *syntax.Selector:
		if member, ok := l.constant(l.root, v); ok && l.enumOf(member) != "" {
			return true
		}
		return all(v.Target)
	case *syntax.Binary:
		return all(v.Left, v.Right)
	case *syntax.Unary:
		return all(v.Operand)
	case *syntax.Index:
		return all(v.List, v.At)
	case *syntax.Slice:
		return all(v.List, v.Low, v.High)
	case *syntax.Conditional:
		return all(v.Condition, v.Then, v.Else)
	case *syntax.Tuple:
		return all(v.Elements...)
	case *syntax.List:
		return all(v.Elements...)
	case *syntax.FunctionCall:
		return all(v.Arguments...)
	}
	return false
}
