package constant

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang/catalog"
)

type vector struct {
	size     int
	integers bool
}

var vectors = map[catalog.Type]vector{
	"vector2.Vector[float64]": {size: 2},
	"vector2.Vector[int]":     {size: 2, integers: true},
	"vector3.Vector[float64]": {size: 3},
	"vector3.Vector[int]":     {size: 3, integers: true},
	"vector4.Vector[float64]": {size: 4},
	"quaternion.Quaternion":   {size: 4},
}

var vectorFields = []string{"x", "y", "z", "w"}

func Encode(t catalog.Type, v Value) (json.RawMessage, error) {
	if t.IsList() {
		if v.Kind != List {
			return nil, errors.New("needs a list like [...]")
		}
		items := make([]json.RawMessage, len(v.Elements))
		for i, element := range v.Elements {
			item, err := Encode(t.Elem(), element)
			if err != nil {
				return nil, fmt.Errorf("item %d %v", i, err)
			}
			items[i] = item
		}
		return json.Marshal(items)
	}

	switch t {
	case "float64", "norm.UFloat64", "norm.SFloat64":
		switch v.Kind {
		case Int:
			return json.Marshal(v.Int)
		case Float:
			return json.Marshal(v.Float)
		}
		return nil, errors.New("needs a number")

	case "int":
		if v.Kind == Int {
			return json.Marshal(v.Int)
		}
		return nil, errors.New("needs an integer")

	case "string":
		if v.Kind == String {
			return json.Marshal(v.Text)
		}
		return nil, errors.New("needs a string")

	case "bool":
		if v.Kind == Bool {
			return json.Marshal(v.Bool)
		}
		return nil, errors.New("needs true or false")

	case "coloring.Color":
		if v.Kind == Color {
			return json.Marshal("#" + v.Text)
		}
		return nil, errors.New("needs a color like #rrggbb")
	}

	if shape, ok := vectors[t]; ok {
		return encodeVector(v, shape)
	}
	if v.Kind != Member {
		return nil, errors.New("takes no literal of this kind")
	}
	if enum, ok := strings.CutPrefix(string(t), catalog.GraphEnum); ok && v.Enum != enum {
		return nil, fmt.Errorf("needs a %s member, not %s", enum, v.Enum)
	}
	return json.Marshal(v.Text)
}

func encodeVector(v Value, shape vector) (json.RawMessage, error) {
	if v.Kind != Tuple || len(v.Elements) != shape.size {
		return nil, fmt.Errorf("needs a %d-value tuple like (%s)", shape.size, strings.Repeat("0, ", shape.size-1)+"0")
	}
	fields := make(map[string]any, shape.size)
	for i, element := range v.Elements {
		switch {
		case element.Kind == Int:
			fields[vectorFields[i]] = element.Int
		case shape.integers:
			return nil, errors.New("needs integer components")
		default:
			fields[vectorFields[i]] = element.Float
		}
	}
	return json.Marshal(fields)
}
