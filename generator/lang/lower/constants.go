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

func (l *lowerer) fold(s *scope, e syntax.Expression) (constant.Value, bool) {
	return constant.Fold(e, constant.Environment{
		Report: l.report,
		IsBound: func(name string) bool {
			return s.symbols[name] != nil || l.root.symbols[name] != nil
		},
	})
}

func (l *lowerer) constant(s *scope, e syntax.Expression) (constant.Value, bool) {
	value, ok := l.fold(s, e)
	return value, ok && value.Storable()
}

func (l *lowerer) encode(typ catalog.Type, e syntax.Expression) (json.RawMessage, error) {
	value, _ := l.fold(l.root, e)
	return constant.Encode(typ, value)
}

func (l *lowerer) constantType(v constant.Value) catalog.Type {
	switch v.Kind {
	case constant.Member:
		return l.enumOf(v)
	case constant.List:
		if len(v.Elements) == 0 {
			return ""
		}
		return l.constantType(v.Elements[0]).ListOf()
	}
	return v.Type()
}

func (l *lowerer) typeOf(op operand) catalog.Type {
	switch {
	case op.wire != nil:
		return op.wire.typ
	case op.constant != nil:
		return l.constantType(*op.constant)
	}
	return ""
}

func (l *lowerer) symbolType(sym *symbol) catalog.Type {
	if sym.kind == variableReadSymbol {
		sym = sym.target
	}
	if sym.valueType != "" {
		return sym.valueType
	}
	return l.constantType(sym.value)
}

func memberKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, " ", ""))
}

func memberName(members []string, written string) string {
	for _, member := range members {
		if memberKey(member) == memberKey(written) {
			return member
		}
	}
	return ""
}

func (l *lowerer) enumMembers(t catalog.Type) (name string, members []string, ok bool) {
	name = strings.TrimPrefix(string(t.Elem()), catalog.GraphEnum)
	if enum, declared := l.enums[name]; declared {
		return name, enum.Members, true
	}
	members, ok = l.catalog.GoEnum(catalog.Type(name))
	return name, members, ok
}

func (l *lowerer) enumOf(member constant.Value) catalog.Type {
	if _, declared := l.enums[member.Enum]; declared {
		return catalog.Type(catalog.GraphEnum + member.Enum)
	}
	if members, ok := l.catalog.GoEnum(catalog.Type(member.Enum)); ok && memberName(members, member.Text) != "" {
		return catalog.Type(member.Enum)
	}
	return ""
}

func (l *lowerer) checkMember(member constant.Value) bool {
	enum, declared := l.enums[member.Enum]
	switch {
	case declared && !slices.Contains(enum.Members, member.Text):
		l.report(member.Position, "enum %s has no member %s; it has %s", member.Enum, member.Text, strings.Join(enum.Members, ", "))
		return false
	case !declared && l.graphs[member.Enum] != nil:
		l.report(member.Position, "%s is a graph; call it to use its results", member.Enum)
		return false
	}
	return true
}

// A constant takes the one type every port it feeds agrees on, else its own.
func (l *lowerer) typeConstants(s *scope) {
	for _, id := range sortedKeys(s.nodes) {
		sym := s.nodes[id]
		if sym.kind != constantSymbol && sym.kind != variableSymbol || sym.value.Kind == constant.Invalid {
			continue
		}
		typ := sym.valueType
		if typ == "" {
			typ = l.constantType(sym.value)
			if agreed := slices.Compact(slices.Sorted(slices.Values(sym.consumers))); len(agreed) == 1 {
				if _, err := constant.Encode(agreed[0], sym.value); err == nil {
					typ = agreed[0]
				}
			}
		}
		data, err := constant.Encode(typ, sym.value)
		if err != nil {
			l.report(sym.value.Position, "%s: %v", sym.name, err)
			continue
		}
		sym.valueType = typ

		if sym.kind == variableSymbol {
			if sym.variablePath != "" {
				sym.encoded = data
			}
			continue
		}

		node := &ir.Node{Kind: ir.Constant, Name: sym.name, Description: sym.description, Value: data}
		if enum, isGraphEnum := strings.CutPrefix(string(typ), catalog.GraphEnum); isGraphEnum {
			node.Kind, node.Enum = ir.EnumConstant, enum
			sym.node = node
			continue
		}
		holder := "parameter.Value[" + string(typ) + "]"
		if members, isGoEnum := l.catalog.GoEnum(typ); isGoEnum {
			holder = "parameter.Enum[" + string(typ) + "]"
			node.Value, _ = json.Marshal(memberName(members, sym.value.Text))
		}
		signature, _ := l.catalog.Node(holder)
		if signature == nil {
			l.report(sym.position, "no parameter node holds a %s", typ)
			continue
		}
		node.NodeType = signature.Type
		sym.node = node
	}
}
