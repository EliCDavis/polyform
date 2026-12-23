package animation

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/vector/vector3"
)

// Curve is a piecewise linear scalar signal, in seconds. Sample it at a
// pose parameter instead of time to use it as a corrective driver.
type Curve []Frame[float64]

func Keyframes[T any](times []float64, values []T) ([]Frame[T], error) {
	if len(times) == 0 || len(times) != len(values) {
		return nil, fmt.Errorf("expected one value per key time and at least one key")
	}
	keys := make([]Frame[T], len(times))
	for i, t := range times {
		keys[i] = NewFrame(t, values[i])
	}
	if err := validate(keys); err != nil {
		return nil, err
	}
	return keys, nil
}

func validate[T any](keys []Frame[T]) error {
	if len(keys) == 0 {
		return fmt.Errorf("empty track")
	}
	for i, k := range keys {
		if math.IsNaN(k.time) || math.IsInf(k.time, 0) || i > 0 && k.time <= keys[i-1].time {
			return fmt.Errorf("expected strictly increasing finite times at key %d", i)
		}
	}
	return nil
}

// Times returns the ordered union of the input key times.
func Times[T any](tracks ...[]Frame[T]) ([]float64, error) {
	var times []float64
	for _, track := range tracks {
		if err := validate(track); err != nil {
			return nil, err
		}
		for _, k := range track {
			times = append(times, k.time)
		}
	}
	slices.Sort(times)
	return slices.Compact(times), nil
}

// Sample holds the endpoint values outside the key range. Keys must be
// nonempty and ordered, as returned by Keyframes.
func Sample[T any](keys []Frame[T], t float64, mix func(T, T, float64) T) T {
	i := sort.Search(len(keys), func(i int) bool { return keys[i].time >= t })
	if i == 0 {
		return keys[0].val
	}
	if i == len(keys) {
		return keys[i-1].val
	}
	a, b := keys[i-1], keys[i]
	return mix(a.val, b.val, (t-a.time)/(b.time-a.time))
}

func Linear(a, b, t float64) float64 { return a + (b-a)*t }

// Validate checks the scalar values as well as the domain. Parameters can
// be negative, for example when a curve is driven by a signed angle.
func (c Curve) Validate() error {
	if err := validate(c); err != nil {
		return err
	}
	for i, k := range c {
		if math.IsNaN(k.val) || math.IsInf(k.val, 0) {
			return fmt.Errorf("nonfinite value at key %d", i)
		}
	}
	return nil
}

// At holds the first and last values outside a nonempty curve's domain.
func (c Curve) At(t float64) float64 { return Sample(c, t, Linear) }

// Map transforms the values of a track while retaining its key times.
func Map[A, B any](keys []Frame[A], f func(A) B) []Frame[B] {
	out := make([]Frame[B], len(keys))
	for i, k := range keys {
		out[i] = NewFrame(k.time, f(k.val))
	}
	return out
}

func (c Curve) AngleAxis(axis vector3.Float64, from, to float64) ([]Frame[quaternion.Quaternion], error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if !(axis.LengthSquared() > 0) || math.IsInf(axis.LengthSquared(), 0) {
		return nil, fmt.Errorf("rotation needs a nonzero axis")
	}
	unit := axis.Normalized()
	return Map(c, func(v float64) quaternion.Quaternion { return quaternion.FromTheta(Linear(from, to, v), unit) }), nil
}

// Deprecated: use quaternion.Slerp.
func Slerp(a, b quaternion.Quaternion, t float64) quaternion.Quaternion {
	return quaternion.Slerp(a, b, t)
}
