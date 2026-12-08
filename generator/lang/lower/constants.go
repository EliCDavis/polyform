package lower

import (
	"encoding/json"
	"errors"
	"fmt"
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

func (l *lowerer) encode(pos syntax.Position, label string, typ catalog.Type, e syntax.Expression) (json.RawMessage, bool) {
	if !l.checkMembers(l.root, e) {
		return nil, false
	}
	value, _ := l.fold(l.root, e)
	data, err := l.encodeValue(typ, value)
	if err != nil {
		l.report(pos, "%s (%s) %v", label, typ, err)
	}
	return data, err == nil
}

func (l *lowerer) encodeValue(typ catalog.Type, v constant.Value) (json.RawMessage, error) {
	if err := l.memberFits(typ, v); err != nil {
		return nil, err
	}
	return constant.Encode(typ, v)
}

func (l *lowerer) memberFits(typ catalog.Type, v constant.Value) error {
	if v.Kind == constant.List {
		for _, element := range v.Elements {
			if err := l.memberFits(typ.Elem(), element); err != nil {
				return err
			}
		}
		return nil
	}
	if v.Kind != constant.Member || typ == "" || typ == catalog.Any {
		return nil
	}
	name, members, isEnum := l.enumMembers(typ)
	_, isGraphEnum := l.enums[v.Enum]
	switch {
	case !isEnum:
		return errors.New("takes no enum member")
	case name != v.Enum && (isGraphEnum || !strings.HasSuffix(name, "."+v.Enum)):
		return fmt.Errorf("needs a %s member, not %s", name, v.Enum)
	case memberName(members, v.Text) == "":
		return fmt.Errorf("needs a %s member, and %s is not one", name, v.Text)
	}
	return nil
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
	for _, enum := range l.catalog.GoEnumsNamed(member.Enum) {
		if members, _ := l.catalog.GoEnum(enum); memberName(members, member.Text) != "" {
			return enum
		}
	}
	return ""
}

func pathStart(e syntax.Expression) syntax.Position {
	for {
		selector, ok := e.(*syntax.Selector)
		if !ok {
			return e.Start()
		}
		e = selector.Target
	}
}

func (l *lowerer) checkMembers(s *scope, e syntax.Expression) bool {
	if list, isList := e.(*syntax.List); isList {
		ok := true
		for _, element := range list.Elements {
			ok = l.checkMembers(s, element) && ok
		}
		return ok
	}
	if _, isSelector := e.(*syntax.Selector); !isSelector {
		return true
	}
	member, isMember := l.fold(s, e)
	if !isMember {
		return true
	}

	var members []string
	named := l.catalog.GoEnumsNamed(member.Enum)
	for _, enum := range named {
		own, _ := l.catalog.GoEnum(enum)
		members = append(members, own...)
	}
	isEnum, has := len(named) > 0, memberName(members, member.Text) != ""
	if enum, declared := l.enums[member.Enum]; declared {
		members, isEnum, has = enum.Members, true, slices.Contains(enum.Members, member.Text)
	}
	switch {
	case has:
		return true
	case isEnum:
		written := make([]string, len(members))
		for i, name := range members {
			written[i] = strings.ReplaceAll(name, " ", "")
		}
		l.report(member.Position, "enum %s has no member %s; it has %s", member.Enum, member.Text, strings.Join(written, ", "))
	case l.graphs[member.Enum] != nil:
		l.report(member.Position, "%s is a graph; call it to use its results", member.Enum)
	default:
		l.report(pathStart(e), "%s is not declared", member.Enum)
	}
	return false
}

// A constant takes the one type every port it feeds agrees on, else its own.
func (l *lowerer) typeConstants(s *scope) {
	reachable := s.reachable()
	for _, id := range sortedKeys(s.nodes) {
		sym := s.nodes[id]
		if sym.kind != constantSymbol && sym.kind != variableSymbol || sym.value.Kind == constant.Invalid {
			continue
		}
		typ := sym.valueType
		if typ == "" {
			typ = l.constantType(sym.value)
			if agreed := slices.Compact(slices.Sorted(slices.Values(sym.consumers))); len(agreed) == 1 {
				if _, err := l.encodeValue(agreed[0], sym.value); err == nil {
					typ = agreed[0]
				}
			}
		}
		if typ == "" && sym.kind == constantSymbol && !reachable[id] {
			continue
		}
		data, err := l.encodeValue(typ, sym.value)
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
