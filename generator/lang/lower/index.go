package lower

import (
	"fmt"
	"slices"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func (l *lowerer) index(s *scope, v *syntax.Index, expected catalog.Type) operand {
	at := l.enumAsIndex(s, l.lower(s, v.At, "int"), v.Position)
	indexType := l.typeOf(at)

	if !indexType.IsList() {
		if elements, ok := l.nodeElements(s, v.List); ok {
			return l.pickElement(s, v, elements, at, expected)
		}
	}
	list := l.lower(s, v.List, "")
	if !list.isList() {
		l.fail(v.Position, "only a list can be indexed, and this is a %s", l.typeOf(list).Describe())
	}

	if indexType.IsList() {
		list, at = l.hold(s, list, ""), l.hold(s, at, indexType)
		switch indexType.Elem() {
		case "bool":
			return l.synthesize(s, v.Position, nodeCall{name: "arrays.Filter", ports: []string{"Array", "Keep"}, output: "Kept"}, expected, catalog.Shape{}, list, at)
		case "int":
			return l.synthesize(s, v.Position, nodeCall{name: "arrays.Gather", ports: []string{"Array", "Indices"}}, expected, catalog.Shape{}, list, at)
		}
		l.fail(v.Position, "a list is indexed by an int, a list of ints or a list of bools, not %s", indexType.Describe())
	}

	if list.constant != nil && at.constant != nil && at.constant.Kind == constant.Int {
		return constantOf(list.constant.Elements[l.elementAt(v, at.constant.Int, len(list.constant.Elements))])
	}
	return l.synthesize(s, v.Position, nodeCall{name: "arrays.Index", ports: []string{"Array", "Index"}}, expected, catalog.Shape{}, l.hold(s, list, ""), at)
}

func (l *lowerer) elementAt(v *syntax.Index, at int64, length int) int {
	i := int(at)
	if i < 0 {
		i += length
	}
	if i < 0 || i >= length {
		l.fail(v.Position, "index %d is outside a list of %d", at, length)
	}
	return i
}

func (l *lowerer) enumAsIndex(s *scope, at operand, pos syntax.Position) operand {
	if member := at.constant; member != nil && member.Kind == constant.Member {
		if enum := l.enumOf(*member); enum != "" {
			_, members, _ := l.enumMembers(enum)
			return constantOf(constant.IntAt(member.Position, int64(slices.Index(members, memberName(members, member.Text)))))
		}
	}
	if at.wire != nil {
		if _, _, isEnum := l.enumMembers(at.wire.typ); isEnum {
			return l.memberIndex(s, pos, at)
		}
	}
	return at
}

// A list of nodes written out in source is indexed element by element, so only the pick is built.
func (l *lowerer) nodeElements(s *scope, e syntax.Expression) ([]syntax.Expression, bool) {
	name, named := e.(*syntax.Identifier)
	if named {
		sym, ok := s.symbols[name.Name]
		if !ok {
			return nil, false
		}
		e = sym.expression
	}
	list, ok := e.(*syntax.List)
	if !ok {
		return nil, false
	}
	if _, isConstant := l.constant(s, list); isConstant {
		return nil, false
	}
	if named {
		s.used[name.Name] = true
	}
	return list.Elements, true
}

func (l *lowerer) pickElement(s *scope, v *syntax.Index, elements []syntax.Expression, at operand, expected catalog.Type) operand {
	if at.constant != nil && at.constant.Kind == constant.Int {
		return l.lower(s, elements[l.elementAt(v, at.constant.Int, len(elements))], expected)
	}

	cases := l.lowerAll(s, elements, expected)
	caseType := wireType(cases...)
	if caseType == "" {
		caseType = expected
	}
	ports := make([]string, len(cases), len(cases)+1)
	for i := range cases {
		cases[i] = l.hold(s, cases[i], caseType)
		ports[i] = fmt.Sprintf("Cases.%d", i)
	}
	return l.synthesize(s, v.Position, nodeCall{name: "logic.Switch", ports: append(ports, "Index")}, expected, catalog.Shape{}, append(cases, at)...)
}

func (l *lowerer) slice(s *scope, v *syntax.Slice, expected catalog.Type) operand {
	list := l.lower(s, v.List, "")
	var low, high operand
	if v.Low != nil {
		low = l.lower(s, v.Low, "int")
	}
	if v.High != nil {
		high = l.lower(s, v.High, "int")
	}
	if !list.isList() {
		l.fail(v.Position, "only a list can be sliced, and this is a %s", l.typeOf(list).Describe())
	}

	if list.constant != nil {
		length := len(list.constant.Elements)
		from, fromKnown := constantBound(low, 0)
		to, toKnown := constantBound(high, length)
		if fromKnown && toKnown {
			clamp := func(i int) int {
				if i < 0 {
					i += length
				}
				return max(0, min(i, length))
			}
			from, to = clamp(from), clamp(to)
			return constantOf(constant.ListAt(v.Position, list.constant.Elements[from:max(from, to)]...))
		}
		list = l.hold(s, list, "")
	}
	slice := nodeCall{name: "arrays.Slice", ports: []string{"Array", "Start", "Count"}}
	if !low.present() {
		low = intAt(v.Position, 0)
	}
	if !high.present() {
		slice.ports = slice.ports[:2]
		return l.synthesize(s, v.Position, slice, expected, catalog.Shape{}, list, low)
	}
	return l.synthesize(s, v.Position, slice, expected, catalog.Shape{}, list, low, l.sliceCount(s, v.Position, list, low, high))
}

func (l *lowerer) sliceCount(s *scope, pos syntax.Position, list, low, high operand) operand {
	var length operand
	absolute := func(bound operand) operand {
		if bound.constant != nil && bound.constant.Int >= 0 {
			return bound
		}
		if !length.present() {
			length = l.synthesize(s, pos, nodeCall{name: "arrays.Length", ports: []string{"Array"}}, "int", catalog.Shape{}, list)
		}
		fromEnd := l.intArithmetic(s, pos, syntax.Add, length, bound)
		if bound.constant != nil {
			return fromEnd
		}
		negative := l.synthesize(s, pos, nodeCall{name: "math.Compare", ports: ab, output: "Less"}.of("int"), "bool", catalog.Shape{Int: true}, bound, intAt(pos, 0))
		return l.synthesize(s, pos, nodeCall{name: "logic.Select", ports: []string{"Condition", "A", "B"}}, "int", catalog.Shape{}, negative, fromEnd, bound)
	}
	end := absolute(high)
	start := absolute(low)
	if start.constant == nil {
		start = l.intMax(s, pos, start)
	}
	return l.intMax(s, pos, l.intArithmetic(s, pos, syntax.Subtract, end, start))
}

func intAt(pos syntax.Position, i int64) operand {
	return constantOf(constant.IntAt(pos, i))
}

func (l *lowerer) intArithmetic(s *scope, pos syntax.Position, op syntax.Operator, x, y operand) operand {
	if y.constant != nil && y.constant.Int == 0 {
		return x
	}
	if x.constant != nil && y.constant != nil {
		if op == syntax.Subtract {
			return intAt(pos, x.constant.Int-y.constant.Int)
		}
		return intAt(pos, x.constant.Int+y.constant.Int)
	}
	return l.synthesize(s, pos, scalarArithmetic[op].of("int"), "int", catalog.Shape{Int: true}, x, y)
}

func (l *lowerer) intMax(s *scope, pos syntax.Position, x operand) operand {
	if x.constant != nil {
		return intAt(pos, max(x.constant.Int, 0))
	}
	return l.synthesize(s, pos, nodeCall{name: "math.Max"}.of("int"), "int", catalog.Shape{Int: true}, x, intAt(pos, 0))
}

func constantBound(bound operand, missing int) (int, bool) {
	switch {
	case !bound.present():
		return missing, true
	case bound.constant != nil && bound.constant.Kind == constant.Int:
		return int(bound.constant.Int), true
	}
	return 0, false
}
