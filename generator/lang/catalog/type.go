package catalog

import "strings"

type Type string

const (
	Any       Type = "any"
	GraphEnum      = "enum/"
)

func (t Type) IsList() bool { return strings.HasPrefix(string(t), "[]") }

func (t Type) Elem() Type { return Type(strings.TrimPrefix(string(t), "[]")) }

func (t Type) ListOf() Type { return "[]" + t }

func (t Type) Describe() string {
	if t == "" {
		return "an untyped value"
	}
	return strings.ReplaceAll(string(t), GraphEnum, "")
}

func (t Type) Constant(accepts ...Type) Type {
	if t == "" || t == Any {
		for _, a := range accepts {
			if !a.IsList() {
				t = a
				break
			}
		}
	}
	if t.IsList() {
		return ""
	}
	return t
}

func (t Type) ListConstant(accepts ...Type) Type {
	if t.IsList() {
		return t
	}
	for _, a := range accepts {
		if a.IsList() {
			return a
		}
	}
	return ""
}

func (t Type) Variable() (listPrefix string, variable string) {
	variable = strings.TrimLeft(string(t), "[]")
	return string(t)[:len(t)-len(variable)], variable
}

type Shape struct {
	Vector int
	Int    bool
	List   bool
}

func (s Shape) Elem() Type {
	if s.Int {
		return "int"
	}
	return "float64"
}

var shapes = map[Type]Shape{
	"float64":                 {},
	"norm.UFloat64":           {},
	"norm.SFloat64":           {},
	"int":                     {Int: true},
	"vector2.Vector[float64]": {Vector: 2},
	"vector2.Vector[int]":     {Vector: 2, Int: true},
	"vector3.Vector[float64]": {Vector: 3},
	"vector3.Vector[int]":     {Vector: 3, Int: true},
}

func (t Type) Shape() (Shape, bool) {
	shape, ok := shapes[t.Elem()]
	shape.List = t.IsList()
	return shape, ok
}
