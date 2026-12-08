package constant

import (
	"math"
	"slices"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

type Environment struct {
	IsBound func(name string) bool
	Report  func(pos syntax.Position, format string, args ...any)
}

func Fold(e syntax.Expression, env Environment) (Value, bool) {
	switch v := e.(type) {
	case *syntax.IntLiteral:
		return IntAt(v.Position, v.Value), true
	case *syntax.FloatLiteral:
		return FloatAt(v.Position, v.Value), true
	case *syntax.BoolLiteral:
		return BoolAt(v.Position, v.Value), true
	case *syntax.StringLiteral:
		return Value{Kind: String, Position: v.Position, Text: v.Value}, true
	case *syntax.ColorLiteral:
		return Value{Kind: Color, Position: v.Position, Text: v.Hex}, true

	case *syntax.Selector:
		enum, ok := unboundPath(v.Target, env)
		return Value{Kind: Member, Position: v.Position, Enum: enum, Text: v.Field}, ok

	case *syntax.Unary:
		x, ok := Fold(v.Operand, env)
		switch {
		case !ok || v.Operator != syntax.Subtract:
		case x.Kind == Int:
			return IntAt(v.Position, -x.Int), true
		case x.Kind == Float:
			return FloatAt(v.Position, -x.Float), true
		}

	case *syntax.Binary:
		x, okX := Fold(v.Left, env)
		y, okY := Fold(v.Right, env)
		if okX && okY && x.IsNumber() && y.IsNumber() {
			return arithmetic(v, x, y, env)
		}

	case *syntax.Tuple:
		elements, ok := foldAll(v.Elements, env)
		if ok && !slices.ContainsFunc(elements, func(e Value) bool { return !e.IsNumber() }) {
			return Value{Kind: Tuple, Position: v.Position, Elements: elements}, true
		}

	case *syntax.List:
		if elements, ok := foldAll(v.Elements, env); ok && isLiteral(v) {
			return ListAt(v.Position, elements...), true
		}

	case *syntax.FunctionCall:
		arguments, ok := foldAll(v.Arguments, env)
		if ok && !slices.ContainsFunc(arguments, func(e Value) bool { return !e.IsNumber() }) {
			return function(v, arguments)
		}
	}
	return Value{}, false
}

// A list is constant only when written out in literals: a computed element gets a node of its own.
func isLiteral(e syntax.Expression) bool {
	switch v := e.(type) {
	case *syntax.IntLiteral, *syntax.FloatLiteral, *syntax.StringLiteral, *syntax.ColorLiteral, *syntax.BoolLiteral, *syntax.Selector:
		return true
	case *syntax.Tuple:
		return !slices.ContainsFunc(v.Elements, func(e syntax.Expression) bool {
			_, isTuple := e.(*syntax.Tuple)
			return isTuple || !isLiteral(e)
		})
	case *syntax.List:
		return !slices.ContainsFunc(v.Elements, func(e syntax.Expression) bool { return !isLiteral(e) })
	}
	return false
}

func foldAll(expressions []syntax.Expression, env Environment) ([]Value, bool) {
	values := make([]Value, len(expressions))
	for i, e := range expressions {
		v, ok := Fold(e, env)
		if !ok {
			return nil, false
		}
		values[i] = v
	}
	return values, true
}

func unboundPath(e syntax.Expression, env Environment) (string, bool) {
	switch v := e.(type) {
	case *syntax.Identifier:
		return v.Name, !env.IsBound(v.Name)
	case *syntax.Selector:
		path, ok := unboundPath(v.Target, env)
		return path + "." + v.Field, ok
	}
	return "", false
}

func arithmetic(v *syntax.Binary, x, y Value, env Environment) (Value, bool) {
	a, b := x.Number(), y.Number()
	if b == 0 && (v.Operator == syntax.Divide || v.Operator == syntax.Modulo) {
		if v.Operator == syntax.Divide {
			env.Report(v.Position, "division by zero")
		} else {
			env.Report(v.Position, "modulo by zero")
		}
		return Value{}, false
	}

	if x.Kind == Int && y.Kind == Int {
		switch v.Operator {
		case syntax.Add:
			return IntAt(v.Position, x.Int+y.Int), true
		case syntax.Subtract:
			return IntAt(v.Position, x.Int-y.Int), true
		case syntax.Multiply:
			return IntAt(v.Position, x.Int*y.Int), true
		case syntax.Divide:
			return IntAt(v.Position, x.Int/y.Int), true
		case syntax.Modulo:
			remainder := x.Int % y.Int
			if remainder != 0 && (remainder < 0) != (y.Int < 0) {
				remainder += y.Int
			}
			return IntAt(v.Position, remainder), true
		}
	}
	switch v.Operator {
	case syntax.Add:
		return FloatAt(v.Position, a+b), true
	case syntax.Subtract:
		return FloatAt(v.Position, a-b), true
	case syntax.Multiply:
		return FloatAt(v.Position, a*b), true
	case syntax.Divide:
		return FloatAt(v.Position, a/b), true
	case syntax.Modulo:
		remainder := math.Mod(a, b)
		if remainder != 0 && (remainder < 0) != (b < 0) {
			remainder += b
		}
		return FloatAt(v.Position, remainder), true
	}
	return Value{}, false
}

func function(v *syntax.FunctionCall, arguments []Value) (Value, bool) {
	values := make([]float64, len(arguments))
	allInt := true
	for i, argument := range arguments {
		allInt = allInt && argument.Kind == Int
		values[i] = argument.Number()
	}
	result := func(f float64, integer bool) (Value, bool) {
		if integer {
			return IntAt(v.Position, int64(f)), true
		}
		return FloatAt(v.Position, f), true
	}

	switch {
	case v.Name == "min" && len(values) > 0:
		return result(slices.Min(values), allInt)
	case v.Name == "max" && len(values) > 0:
		return result(slices.Max(values), allInt)
	case v.Name == "clamp" && len(values) == 3:
		low, high := min(values[1], values[2]), max(values[1], values[2])
		return result(max(low, min(values[0], high)), allInt)
	case len(values) != 1:
		return Value{}, false
	}
	switch v.Name {
	case "round":
		return result(math.Round(values[0]), true)
	case "floor":
		return result(math.Floor(values[0]), true)
	case "ceil":
		return result(math.Ceil(values[0]), true)
	case "abs":
		return result(math.Abs(values[0]), allInt)
	case "sqrt":
		if values[0] >= 0 {
			return result(math.Sqrt(values[0]), false)
		}
	}
	return Value{}, false
}
