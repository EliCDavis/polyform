package lower

import (
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func isNone(e syntax.Expression) bool {
	_, ok := e.(*syntax.None)
	return ok
}

func (l *lowerer) conditional(s *scope, v *syntax.Conditional, expected catalog.Type) operand {
	condition := l.lower(s, v.Condition, "bool")
	thenNone, elseNone := isNone(v.Then), isNone(v.Else)
	if known := condition.constant; known != nil && known.Kind == constant.Bool && !thenNone && !elseNone {
		if known.Bool {
			return l.lower(s, v.Then, expected)
		}
		return l.lower(s, v.Else, expected)
	}
	conditionType := l.typeOf(condition)
	if conditionType.Elem() != "bool" {
		l.fail(v.Position, "? needs a bool before it, not %s", conditionType.Describe())
	}
	perElement := conditionType.IsList()

	if thenNone || elseNone {
		switch {
		case thenNone && elseNone:
			l.fail(v.Position, "one branch of ?: must be a value, not none")
		case perElement:
			l.fail(v.Position, "none needs a single bool before ?, not a list of them")
		}
		branch, port := v.Then, "A"
		if thenNone {
			branch, port = v.Else, "B"
		}
		kept := l.hold(s, l.lower(s, branch, expected), expected)
		return l.synthesize(s, v.Position, nodeCall{name: "logic.Select", ports: []string{"Condition", port}}, expected, catalog.Shape{}, condition, kept)
	}

	a := l.lower(s, v.Then, expected)
	b := l.lower(s, v.Else, expected)
	if perElement && (a.isList() || b.isList()) {
		for _, side := range []*operand{&a, &b} {
			if side.wire != nil && !side.wire.typ.IsList() {
				asList := nodeCall{name: "arrays.FromElements", ports: []string{"Elements.0"}}
				*side = l.synthesize(s, v.Position, asList, side.wire.typ.ListOf(), catalog.Shape{}, *side)
			}
		}
	}

	branchType := wireType(a, b)
	if branchType == "" && !perElement {
		branchType = expected
	}
	if branchType == "" {
		branchType = l.typeOf(a)
		if branchType == "int" && l.typeOf(b) == "float64" {
			branchType = "float64"
		}
	}
	for _, side := range []*operand{&a, &b} {
		if side.constant == nil {
			continue
		}
		value, typ := *side.constant, branchType
		switch {
		case value.Kind == constant.List && !typ.IsList():
			typ = typ.ListOf()
		case value.Kind != constant.List && typ.IsList():
			value = constant.ListAt(value.Position, value)
		}
		*side = l.anonymousConstant(s, value, typ)
	}
	return l.synthesize(s, v.Position, nodeCall{name: "logic.Select", ports: []string{"Condition", "A", "B"}}, expected, catalog.Shape{List: perElement}, condition, a, b)
}
