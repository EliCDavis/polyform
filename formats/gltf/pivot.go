package gltf

import (
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/vector/vector3"
)

// Pivot returns a new addressable parent, preserving the child's rest transform.
func Pivot(name string, model *PolyformModel, origin vector3.Float64, rotation quaternion.Quaternion, scale vector3.Float64) *PolyformModel {
	local := trs.Position(origin.Scale(-1))
	parent := trs.New(origin, rotation, scale)
	return &PolyformModel{Name: name, TRS: &parent, Children: []*PolyformModel{{TRS: &local, Children: []*PolyformModel{model}}}}
}
