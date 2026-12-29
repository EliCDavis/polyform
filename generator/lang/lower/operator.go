package lower

import (
	"fmt"
	"slices"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/constant"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

var (
	ab = []string{"A", "B"}
	in = []string{"In"}
)

var comparisons = map[syntax.Operator]string{
	syntax.Less:         "Less",
	syntax.LessEqual:    "Less Or Equal",
	syntax.Greater:      "Greater",
	syntax.GreaterEqual: "Greater Or Equal",
	syntax.Equal:        "Equal",
	syntax.NotEqual:     "Not Equal",
}

var scalarArithmetic = map[syntax.Operator]nodeCall{
	syntax.Add:      {name: "math.Add"},
	syntax.Multiply: {name: "math.Multiply"},
	syntax.Subtract: {name: "math.Subtract", ports: ab},
	syntax.Divide:   {name: "math.Divide", ports: []string{"Dividend", "Divisor"}},
	syntax.Modulo:   {name: "math.Modulo", ports: ab},
}

var vectorArithmetic = map[syntax.Operator]nodeCall{
	syntax.Add:      {name: "Sum"},
	syntax.Subtract: {name: "Subtract", ports: ab},
	syntax.Multiply: {name: "Multiply", ports: ab},
}

func (l *lowerer) unary(s *scope, v *syntax.Unary, expected catalog.Type) operand {
	x := l.lower(s, v.Operand, "")
	typ := l.typeOf(x)
	if v.Operator == syntax.Not {
		if typ.Elem() != "bool" {
			l.fail(v.Position, "! takes a bool, not %s", typ.Describe())
		}
		return l.synthesize(s, v.Position, nodeCall{name: "math.Not"}, expected, catalog.Shape{List: typ.IsList()}, x)
	}
	shape, ok := typ.Shape()
	if !ok {
		l.fail(v.Position, "cannot negate a %s", typ)
	}
	call := nodeCall{name: "math.Negate"}
	if shape.Vector > 0 {
		call.name = fmt.Sprintf("vector%d.Inverse", shape.Vector)
	}
	return l.synthesize(s, v.Position, call.of(shape.Elem()), expected, shape, x)
}

func (l *lowerer) binary(s *scope, v *syntax.Binary, expected catalog.Type) operand {
	if v.Operator == syntax.And || v.Operator == syntax.Or {
		return l.logical(s, v, expected)
	}
	x := l.lower(s, v.Left, "")
	y := l.lower(s, v.Right, "")
	tx, ty := l.typeOf(x), l.typeOf(y)
	list := tx.IsList() || ty.IsList()

	if v.Operator == syntax.Equal || v.Operator == syntax.NotEqual {
		if result, isEnum := l.compareEnums(s, v, x, y, expected); isEnum {
			return result
		}
		if tx.Elem() == "string" && ty.Elem() == "string" {
			return l.synthesize(s, v.Position, nodeCall{name: "text.Equal", ports: ab, output: comparisons[v.Operator]}, expected, catalog.Shape{List: list}, x, y)
		}
	}

	sx, okX := tx.Shape()
	sy, okY := ty.Shape()
	shape := catalog.Shape{Vector: max(sx.Vector, sy.Vector), Int: sx.Int && sy.Int, List: list}
	if output, compares := comparisons[v.Operator]; compares {
		if !okX || !okY || shape.Vector > 0 {
			l.fail(v.Position, "%s compares numbers, not %s and %s", v.Operator, tx.Describe(), ty.Describe())
		}
		return l.synthesize(s, v.Position, nodeCall{name: "math.Compare", ports: ab, output: output}.of(shape.Elem()), expected, shape, x, y)
	}
	if !okX || !okY {
		l.fail(v.Position, "cannot apply %s to %s and %s", v.Operator, tx.Describe(), ty.Describe())
	}

	switch {
	case shape.Vector == 0:
		return l.synthesize(s, v.Position, scalarArithmetic[v.Operator].of(shape.Elem()), expected, shape, x, y)

	case sx.Vector == sy.Vector:
		call, ok := vectorArithmetic[v.Operator]
		if !ok && v.Operator == syntax.Modulo {
			l.fail(v.Position, "%% takes numbers, not vectors")
		}
		if !ok {
			l.fail(v.Position, "vectors cannot be divided; scale by 1/x instead")
		}
		call.name = fmt.Sprintf("vector%d.%s", shape.Vector, call.name)
		return l.synthesize(s, v.Position, call.of(shape.Elem()), expected, shape, x, y)

	case sy.Vector == 0 && (v.Operator == syntax.Multiply || v.Operator == syntax.Divide):
		return l.scale(s, v, x, y, sx, sy, expected)
	case sx.Vector == 0 && v.Operator == syntax.Multiply:
		return l.scale(s, v, y, x, sy, sx, expected)
	}
	l.fail(v.Position, "cannot apply %s to %s and %s", v.Operator, tx, ty)
	return operand{}
}

func (l *lowerer) scale(s *scope, v *syntax.Binary, vector, amount operand, shape, amountShape catalog.Shape, expected catalog.Type) operand {
	shape.List = shape.List || amountShape.List
	if v.Operator == syntax.Divide {
		switch {
		case amount.constant != nil && amount.constant.Number() != 0:
			amount = constantOf(constant.FloatAt(amount.constant.Position, 1/amount.constant.Number()))
		case amount.constant != nil:
			l.fail(v.Position, "division by zero")
		case shape.Int:
			l.fail(v.Position, "an int vector cannot be divided by a computed number")
		default:
			one := constantOf(constant.FloatAt(v.Position, 1))
			amount = l.synthesize(s, v.Position, scalarArithmetic[syntax.Divide].of("float64"), "float64", catalog.Shape{List: amountShape.List}, one, amount)
		}
	}
	call := nodeCall{name: fmt.Sprintf("vector%d.Scale", shape.Vector), ports: []string{"Vector", "Amount"}}
	return l.synthesize(s, v.Position, call.of(shape.Elem()), expected, shape, vector, amount)
}

// A chain of one operator, a && b && c, lowers to one node.
func (l *lowerer) logical(s *scope, v *syntax.Binary, expected catalog.Type) operand {
	terms := []syntax.Expression{v.Right}
	left := v.Left
	for {
		inner, ok := left.(*syntax.Binary)
		if !ok || inner.Operator != v.Operator {
			break
		}
		terms = append(terms, inner.Right)
		left = inner.Left
	}
	terms = append(terms, left)
	slices.Reverse(terms)

	arguments := l.lowerAll(s, terms, "")
	described := make([]string, len(arguments))
	allBool, list := true, false
	for i, argument := range arguments {
		typ := l.typeOf(argument)
		described[i] = typ.Describe()
		allBool = allBool && typ.Elem() == "bool"
		list = list || typ.IsList()
	}
	if !allBool {
		l.fail(v.Position, "%s takes bools, not %s", v.Operator, strings.Join(described, " and "))
	}
	name := "logic.And"
	if v.Operator == syntax.Or {
		name = "logic.Or"
	}
	return l.synthesize(s, v.Position, nodeCall{name: name}, expected, catalog.Shape{List: list}, arguments...)
}

func (l *lowerer) memberIndex(s *scope, pos syntax.Position, enum operand) operand {
	call := nodeCall{name: "enum.MemberIndex", ports: []string{valuePort}}
	return l.synthesize(s, pos, call, "int", catalog.Shape{List: enum.wire.typ.IsList()}, enum)
}

func (l *lowerer) compareEnums(s *scope, v *syntax.Binary, x, y operand, expected catalog.Type) (result operand, isEnum bool) {
	tx, ty := l.typeOf(x), l.typeOf(y)
	name, members, ok := l.enumMembers(tx)
	if !ok {
		if name, members, ok = l.enumMembers(ty); !ok {
			return operand{}, false
		}
	}
	if x.wire != nil && y.wire != nil && tx.Elem() != ty.Elem() {
		l.fail(v.Position, "%s compares values of one enum, not %s and %s", v.Operator, tx.Describe(), ty.Describe())
	}

	index := func(side operand) operand {
		if side.wire != nil {
			if _, _, ok := l.enumMembers(side.wire.typ); !ok {
				l.fail(v.Position, "%s compares an enum with a member of it, not with %s", v.Operator, side.wire.typ.Describe())
			}
			return l.memberIndex(s, v.Position, side)
		}
		member := side.constant
		if member.Kind != constant.Member {
			l.fail(v.Position, "%s compares an enum with a member like Enum.Member", v.Operator)
		}
		if member.Enum != name {
			l.fail(member.Position, "%s.%s is a member of %s, not of %s", member.Enum, member.Text, member.Enum, name)
		}
		at := slices.IndexFunc(members, func(m string) bool { return memberKey(m) == memberKey(member.Text) })
		if at == -1 {
			l.fail(member.Position, "the enum has no member %s; it has %s", member.Text, strings.Join(members, ", "))
		}
		return constantOf(constant.IntAt(member.Position, int64(at)))
	}
	ix, iy := index(x), index(y)
	if ix.constant != nil && iy.constant != nil {
		same := ix.constant.Int == iy.constant.Int
		return constantOf(constant.BoolAt(v.Position, same == (v.Operator == syntax.Equal))), true
	}
	shape := catalog.Shape{Int: true, List: tx.IsList() || ty.IsList()}
	return l.synthesize(s, v.Position, nodeCall{name: "math.Compare[int]", ports: ab, output: comparisons[v.Operator]}, expected, shape, ix, iy), true
}

type vectorFunction struct {
	arity  int
	call   nodeCall
	vector bool
}

var vectorFunctions = map[string]vectorFunction{
	"normalize": {arity: 1, call: nodeCall{name: "Normalize", ports: in, output: "Normalized"}, vector: true},
	"dot":       {arity: 2, call: nodeCall{name: "Dot", ports: ab, output: "Dot"}},
	"length":    {arity: 1, call: nodeCall{name: "Length[float64]", ports: in}},
	"distance":  {arity: 2, call: nodeCall{name: "Distance[float64]", ports: ab}},
}

type numberFunction struct {
	// 0 takes one or more.
	arity   int
	call    nodeCall
	generic bool
}

var numberFunctions = map[string]numberFunction{
	"min":   {call: nodeCall{name: "math.Min"}, generic: true},
	"max":   {call: nodeCall{name: "math.Max"}, generic: true},
	"clamp": {arity: 3, call: nodeCall{name: "math.Clamp", ports: []string{"Value", "Min", "Max"}}, generic: true},
	"abs":   {arity: 1, call: nodeCall{name: "math.Abs", ports: in}},
	"sqrt":  {arity: 1, call: nodeCall{name: "math.SquareRoot", ports: in}},
	"round": {arity: 1, call: nodeCall{name: "math.Round", ports: in, output: "Float"}},
	"floor": {arity: 1, call: nodeCall{name: "math.Round", ports: in, output: "Down"}},
	"ceil":  {arity: 1, call: nodeCall{name: "math.Round", ports: in, output: "Up"}},
}

var intRounding = map[string]string{"Float": "Int", "Down": "Down Int", "Up": "Up Int"}

func (l *lowerer) function(s *scope, v *syntax.FunctionCall, expected catalog.Type) operand {
	wanted, _ := expected.Shape()
	count := len(v.Arguments)
	if f, ok := vectorFunctions[v.Name]; ok {
		if count != f.arity {
			l.fail(v.Position, "%s takes %d vector(s), not %d", v.Name, f.arity, count)
		}
		arguments, shape := l.functionArguments(s, v, true, "")
		f.call.name = fmt.Sprintf("vector%d.%s", shape.Vector, f.call.name)
		if !f.vector {
			shape = catalog.Shape{List: shape.List, Int: wanted.Int && wanted.Vector == 0}
		}
		return l.synthesize(s, v.Position, f.call, expected, shape, arguments...)
	}

	f := numberFunctions[v.Name]
	var each catalog.Type
	if f.generic && wanted.Int {
		each = "int"
	}
	arguments, shape := l.functionArguments(s, v, false, each)
	switch {
	case f.arity == 0 && count == 0:
		l.fail(v.Position, "%s needs at least one value", v.Name)
	case f.arity == 3 && count != 3:
		l.fail(v.Position, "clamp takes three values, clamp(x, min, max), not %d", count)
	case f.arity == 1 && count != 1:
		l.fail(v.Position, "%s takes one value, not %d", v.Name, count)
	case f.arity == 0 && count == 1 && shape.List:
		shape.List = false
		f.call = nodeCall{name: f.call.name + "Array", ports: in}
	}
	if !f.generic {
		shape = catalog.Shape{List: shape.List}
		if f.call.output != "" && wanted.Int {
			f.call.output = intRounding[f.call.output]
		}
		return l.synthesize(s, v.Position, f.call, expected, shape, arguments...)
	}
	return l.synthesize(s, v.Position, f.call.of(shape.Elem()), expected, shape, arguments...)
}

func (l *lowerer) functionArguments(s *scope, v *syntax.FunctionCall, vectors bool, expected catalog.Type) ([]operand, catalog.Shape) {
	arguments := make([]operand, len(v.Arguments))
	shape := catalog.Shape{Int: !vectors}
	for i, e := range v.Arguments {
		arguments[i] = l.lower(s, e, expected)
		typ := l.typeOf(arguments[i])
		got, ok := typ.Shape()
		switch {
		case vectors && (!ok || got.Vector == 0 || shape.Vector != 0 && got.Vector != shape.Vector):
			l.fail(e.Start(), "%s takes vectors of one size, not %s", v.Name, typ.Describe())
		case !vectors && (!ok || got.Vector > 0):
			l.fail(e.Start(), "%s takes numbers, not %s", v.Name, typ.Describe())
		}
		shape.Vector = got.Vector
		shape.Int = shape.Int && got.Int
		shape.List = shape.List || got.List
	}
	return arguments, shape
}
