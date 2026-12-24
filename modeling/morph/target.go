package morph

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/surface"
	"github.com/EliCDavis/vector/vector3"
)

// Copies share these slices, so never write to them.
type Target struct {
	Name      string
	Positions []vector3.Float64
	Normals   []vector3.Float64
	base      modeling.Mesh
}

// Is compares identity, not shape: copies of one target share its Positions.
func (t Target) Is(other Target) bool {
	return len(t.Positions) > 0 && len(other.Positions) > 0 && &t.Positions[0] == &other.Positions[0]
}

func (t Target) sameTopology(b modeling.Mesh) error {
	a := t.base
	if !a.HasFloat3Attribute(modeling.PositionAttribute) || !b.HasFloat3Attribute(modeling.PositionAttribute) {
		return fmt.Errorf("both morph meshes need positions")
	}
	count := a.Float3Attribute(modeling.PositionAttribute).Len()
	other := b.Float3Attribute(modeling.PositionAttribute).Len()
	if count == 0 || count != other || a.Topology() != b.Topology() {
		return fmt.Errorf("morph layout changed from %v (%d vertices) to %v (%d vertices)", a.Topology(), count, b.Topology(), other)
	}
	for _, m := range []modeling.Mesh{a, b} {
		if m.HasFloat3Attribute(modeling.NormalAttribute) && m.Float3Attribute(modeling.NormalAttribute).Len() != count {
			return fmt.Errorf("morph normal count must equal position count (%d)", count)
		}
	}
	x, y := a.Indices(), b.Indices()
	if x.Len() != y.Len() {
		return fmt.Errorf("morph index count changed")
	}
	for i := 0; i < x.Len(); i++ {
		if x.At(i) < 0 || x.At(i) >= count {
			return fmt.Errorf("morph vertex index %d out of range at %d", x.At(i), i)
		}
		if x.At(i) != y.At(i) {
			return fmt.Errorf("morph index %d changed", i)
		}
	}
	return nil
}

func Between(name string, base, shape modeling.Mesh) (Target, error) {
	t := Target{Name: name, base: base}
	if err := t.sameTopology(shape); err != nil {
		return Target{}, err
	}
	diff := func(key string) []vector3.Float64 {
		a, b := base.Float3Attribute(key), shape.Float3Attribute(key)
		d := make([]vector3.Float64, a.Len())
		for i := range d {
			d[i] = b.At(i).Sub(a.At(i))
		}
		return d
	}
	t.Positions = diff(modeling.PositionAttribute)
	if base.HasFloat3Attribute(modeling.NormalAttribute) && shape.HasFloat3Attribute(modeling.NormalAttribute) {
		t.Normals = diff(modeling.NormalAttribute)
	}
	return t, t.Validate(base)
}

func (t Target) Validate(base modeling.Mesh) error {
	if err := t.sameTopology(base); err != nil {
		return err
	}
	if len(t.Positions) != base.Float3Attribute(modeling.PositionAttribute).Len() || t.Normals != nil && (len(t.Normals) != len(t.Positions) || !base.HasFloat3Attribute(modeling.NormalAttribute)) {
		return fmt.Errorf("invalid morph attribute lengths for %q", t.Name)
	}
	for _, vs := range [][]vector3.Float64{t.Positions, t.Normals} {
		for _, v := range vs {
			if math.IsNaN(v.LengthSquared()) || math.IsInf(v.LengthSquared(), 0) {
				return fmt.Errorf("nonfinite morph %q", t.Name)
			}
		}
	}
	return nil
}

func (t Target) Mask(weight func(vector3.Float64) float64) Target {
	p := t.base.Float3Attribute(modeling.PositionAttribute)
	out := t
	out.Positions = make([]vector3.Float64, len(t.Positions))
	if t.Normals != nil {
		out.Normals = make([]vector3.Float64, len(t.Normals))
	}
	for i, d := range t.Positions {
		w := weight(p.At(i))
		out.Positions[i] = d.Scale(w)
		if t.Normals != nil {
			out.Normals[i] = t.Normals[i].Scale(w)
		}
	}
	return out
}

func (t Target) Mirror(name string, origin, normal vector3.Float64, maxDistance float64) (Target, error) {
	if !(normal.LengthSquared() > 0) || math.IsInf(normal.LengthSquared(), 0) {
		return Target{}, fmt.Errorf("invalid mirror normal")
	}
	if err := t.Validate(t.base); err != nil {
		return Target{}, err
	}
	axis := normal.Normalized()
	points := make([]vector3.Float64, len(t.Positions))
	t.base.ScanFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) { points[i] = origin.Add(p.Sub(origin).Reflect(axis)) })
	b, err := surface.Bind(t.base, points, maxDistance)
	if err != nil {
		return Target{}, err
	}
	sample := func(d []vector3.Float64) []vector3.Float64 {
		if d == nil {
			return nil
		}
		result := make([]vector3.Float64, len(points))
		for i := range result {
			s := b.Sample(i)
			var delta vector3.Float64
			for k, j := range s.Vertices {
				delta = delta.Add(d[j].Scale(s.Weights[k]))
			}
			result[i] = delta.Reflect(axis)
		}
		return result
	}
	return Target{Name: name, base: t.base, Positions: sample(t.Positions), Normals: sample(t.Normals)}, nil
}

func (t Target) Transfer(b surface.Binding, attachment modeling.Mesh) (Target, error) {
	if !attachment.HasFloat3Attribute(modeling.PositionAttribute) || b.Len() != attachment.Float3Attribute(modeling.PositionAttribute).Len() {
		return Target{}, fmt.Errorf("attachment vertex count changed")
	}
	shape, err := Targets{t}.Apply(t.base, []float64{1})
	if err != nil {
		return Target{}, err
	}
	points, err := b.Evaluate(shape)
	if err != nil {
		return Target{}, err
	}
	out, err := Between(t.Name, attachment, attachment.SetFloat3Attribute(modeling.PositionAttribute, points))
	out.Normals = nil
	return out, err
}

type Targets []Target

func (targets Targets) Apply(base modeling.Mesh, weights []float64) (modeling.Mesh, error) {
	if len(targets) != len(weights) {
		return modeling.Mesh{}, fmt.Errorf("expected %d morph weights, got %d", len(targets), len(weights))
	}
	normals := false
	for i, t := range targets {
		if err := t.Validate(base); err != nil {
			return modeling.Mesh{}, err
		}
		if math.IsNaN(weights[i]) || math.IsInf(weights[i], 0) {
			return modeling.Mesh{}, fmt.Errorf("invalid morph weight %d", i)
		}
		normals = normals || t.Normals != nil
	}
	if len(targets) == 0 {
		return base, nil
	}
	result := base.ModifyFloat3Attribute(modeling.PositionAttribute, func(i int, p vector3.Float64) vector3.Float64 {
		for j, t := range targets {
			p = p.Add(t.Positions[i].Scale(weights[j]))
		}
		return p
	})
	if normals {
		result = result.ModifyFloat3Attribute(modeling.NormalAttribute, func(i int, p vector3.Float64) vector3.Float64 {
			for j, t := range targets {
				if t.Normals != nil {
					p = p.Add(t.Normals[i].Scale(weights[j]))
				}
			}
			if p.LengthSquared() == 0 {
				return p
			}
			return p.Normalized()
		})
	}
	return result, nil
}
