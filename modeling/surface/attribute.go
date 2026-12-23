package surface

import (
	"fmt"

	"github.com/EliCDavis/iter"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

func sampleAttribute[T any](b Binding, m modeling.Mesh, key string, has func(modeling.Mesh, string) bool, read func(modeling.Mesh, string) *iter.ArrayIterator[T], mix func([3]T, [3]float64) T) ([]T, error) {
	if !has(m, key) {
		return nil, fmt.Errorf("mesh has no %q attribute of this size", key)
	}
	values := read(m, key)
	if values.Len() != b.count {
		return nil, fmt.Errorf("attribute %q has %d values, expected %d", key, values.Len(), b.count)
	}
	return Interpolate(b, m, values.At, mix)
}

func weightedSum[T interface {
	Scale(float64) T
	Add(T) T
}](v [3]T, w [3]float64) T {
	return v[0].Scale(w[0]).Add(v[1].Scale(w[1])).Add(v[2].Scale(w[2]))
}

// SampleAttribute1D interpolates a continuous 1D vertex attribute without applying attachment offsets.
func SampleAttribute1D(b Binding, source modeling.Mesh, key string) ([]float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat1Attribute, modeling.Mesh.Float1Attribute, func(v [3]float64, w [3]float64) float64 { return v[0]*w[0] + v[1]*w[1] + v[2]*w[2] })
}

// SampleAttribute2D interpolates a continuous 2D vertex attribute without applying attachment offsets.
func SampleAttribute2D(b Binding, source modeling.Mesh, key string) ([]vector2.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat2Attribute, modeling.Mesh.Float2Attribute, weightedSum[vector2.Float64])
}

// SampleAttribute3D interpolates a continuous 3D vertex attribute without applying attachment offsets.
func SampleAttribute3D(b Binding, source modeling.Mesh, key string) ([]vector3.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat3Attribute, modeling.Mesh.Float3Attribute, weightedSum[vector3.Float64])
}

// SampleAttribute4D interpolates a continuous 4D vertex attribute without applying attachment offsets.
func SampleAttribute4D(b Binding, source modeling.Mesh, key string) ([]vector4.Float64, error) {
	return sampleAttribute(b, source, key, modeling.Mesh.HasFloat4Attribute, modeling.Mesh.Float4Attribute, weightedSum[vector4.Float64])
}
