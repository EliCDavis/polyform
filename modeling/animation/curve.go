package animation

import (
	"fmt"
	"math"
	"sort"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/vector/vector3"
)

type Curve []Frame[float64]

func (c Curve) Validate() error {
	if err := Frames[float64](c).Validate(); err != nil {
		return err
	}
	for i, k := range c {
		if math.IsNaN(k.val) || math.IsInf(k.val, 0) {
			return fmt.Errorf("nonfinite value at key %d", i)
		}
	}
	return nil
}

func (c Curve) At(t float64) float64 { return Frames[float64](c).At(t, scalar.Lerp) }

// c(inner(t))
func (c Curve) Compose(inner Curve) (Curve, error) {
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("outer: %w", err)
	}
	if err := inner.Validate(); err != nil {
		return nil, fmt.Errorf("inner: %w", err)
	}
	out := make(Curve, 0, len(inner))
	for i, a := range inner {
		out = append(out, NewFrame(a.time, c.At(a.val)))
		if i+1 == len(inner) {
			break
		}
		b := inner[i+1]
		if a.val == b.val {
			continue
		}
		low, high := min(a.val, b.val), max(a.val, b.val)
		first := sort.Search(len(c), func(j int) bool { return c[j].time > low })
		end := sort.Search(len(c), func(j int) bool { return c[j].time >= high })
		for j := first; j < end; j++ {
			k := j
			if a.val > b.val {
				k = end - 1 - (j - first)
			}
			key := c[k]
			t := scalar.Lerp(a.time, b.time, (key.time-a.val)/(b.val-a.val))
			if t > out[len(out)-1].time && t < b.time {
				out = append(out, NewFrame(t, key.val))
			}
		}
	}
	return out, nil
}

func (c Curve) AngleAxis(axis vector3.Float64, from, to float64) ([]Frame[quaternion.Quaternion], error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if !(axis.LengthSquared() > 0) || math.IsInf(axis.LengthSquared(), 0) {
		return nil, fmt.Errorf("rotation needs a nonzero axis")
	}
	unit := axis.Normalized()
	out := make([]Frame[quaternion.Quaternion], len(c))
	for i, k := range c {
		out[i] = NewFrame(k.time, quaternion.FromTheta(scalar.Lerp(from, to, k.val), unit))
	}
	return out, nil
}

func (c Curve) Vectors(from, to vector3.Float64) []Frame[vector3.Float64] {
	out := make([]Frame[vector3.Float64], len(c))
	for i, k := range c {
		out[i] = NewFrame(k.time, vector3.Lerp(from, to, k.val))
	}
	return out
}
