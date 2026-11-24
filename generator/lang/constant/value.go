package constant

import (
	"fmt"
	"slices"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

type Kind uint8

const (
	Invalid Kind = iota
	Int
	Float
	String
	Bool
	Color
	Tuple
	List
	Member
)

type Value struct {
	Kind     Kind
	Position syntax.Position
	Int      int64
	Float    float64
	Bool     bool
	// Text is a String's text, a Color's hex digits or a Member's name.
	Text     string
	Enum     string
	Elements []Value
}

func IntAt(pos syntax.Position, n int64) Value {
	return Value{Kind: Int, Position: pos, Int: n}
}

func FloatAt(pos syntax.Position, f float64) Value {
	return Value{Kind: Float, Position: pos, Float: f}
}

func BoolAt(pos syntax.Position, b bool) Value {
	return Value{Kind: Bool, Position: pos, Bool: b}
}

func ListAt(pos syntax.Position, elements ...Value) Value {
	return Value{Kind: List, Position: pos, Elements: elements}
}

func (v Value) IsNumber() bool {
	return v.Kind == Int || v.Kind == Float
}

func (v Value) Number() float64 {
	if v.Kind == Int {
		return float64(v.Int)
	}
	return v.Float
}

// Type is "" for lists and enum members, whose type depends on the enums in scope.
func (v Value) Type() catalog.Type {
	switch v.Kind {
	case Int:
		return "int"
	case Float:
		return "float64"
	case String:
		return "string"
	case Bool:
		return "bool"
	case Color:
		return "coloring.Color"
	case Tuple:
		return catalog.Type(fmt.Sprintf("vector%d.Vector[float64]", len(v.Elements)))
	}
	return ""
}

// One parameter node cannot hold a list of lists or of enum members.
func (v Value) Storable() bool {
	return v.Kind != List || !slices.ContainsFunc(v.Elements, func(e Value) bool {
		return e.Kind == List || e.Kind == Member
	})
}
