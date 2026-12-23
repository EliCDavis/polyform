package animation

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/quaternion"
)

// Layer maps output seconds to local clip time. Influence is sampled in
// output seconds. A nil curve means full influence within the active interval.
type Layer struct {
	Start     float64
	Repeat    bool
	Influence Curve
	Additive  bool
}

func (l Layer) Validate() error {
	if math.IsNaN(l.Start) || math.IsInf(l.Start, 0) {
		return fmt.Errorf("invalid start time")
	}
	if l.Influence != nil {
		return l.Influence.Validate()
	}
	return nil
}

func (l Layer) At(t, duration float64) (local, weight float64) {
	local = t - l.Start
	if local < 0 || duration <= 0 {
		return 0, 0
	}
	if l.Repeat {
		local = math.Mod(local, duration)
	} else if local > duration {
		return duration, 0
	}
	if len(l.Influence) == 0 {
		return local, 1
	}
	return local, l.Influence.At(t)
}

// Rotation blends absolute orientations or applies a local-space delta
// relative to reference. The reference for a rig's rest-relative tracks is identity.
func (l Layer) Rotation(base, overlay, reference quaternion.Quaternion, weight float64) quaternion.Quaternion {
	if !l.Additive {
		return quaternion.Slerp(base, overlay, weight)
	}
	inverse := quaternion.New(reference.Dir().Scale(-1), reference.W())
	delta := inverse.Multiply(overlay)
	return base.Multiply(quaternion.Slerp(quaternion.Identity(), delta, weight)).Normalize()
}

// Bake evaluates arbitrary time-dependent values over a closed time interval.
// The result includes both endpoints.
func Bake[T any](duration float64, count int, at func(float64) T) ([]Frame[T], error) {
	if !(duration > 0) || math.IsInf(duration, 0) || count < 2 {
		return nil, fmt.Errorf("expected a positive duration and at least two samples")
	}
	keys := make([]Frame[T], count)
	for i := range keys {
		t := duration * (float64(i) / float64(count-1))
		keys[i] = NewFrame(t, at(t))
	}
	return keys, nil
}

// LayerRotation samples an overlay relative to its first key when additive.
func LayerRotation(base, overlay []Frame[quaternion.Quaternion], layer Layer, duration float64, samples int) ([]Frame[quaternion.Quaternion], error) {
	if err := layer.Validate(); err != nil {
		return nil, err
	}
	if err := validate(base); err != nil {
		return nil, fmt.Errorf("base: %w", err)
	}
	if err := validate(overlay); err != nil {
		return nil, fmt.Errorf("overlay: %w", err)
	}
	if overlay[len(overlay)-1].Time() <= 0 {
		return nil, fmt.Errorf("overlay must end at a positive time")
	}
	return Bake(duration, samples, func(t float64) quaternion.Quaternion {
		a := Sample(base, t, quaternion.Slerp)
		u, w := layer.At(t, overlay[len(overlay)-1].Time())
		if w == 0 {
			return a
		}
		return layer.Rotation(a, Sample(overlay, u, quaternion.Slerp), overlay[0].Val(), w)
	})
}
