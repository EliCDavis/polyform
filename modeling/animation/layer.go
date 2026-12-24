package animation

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/quaternion"
)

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

func (l Layer) Rotation(base, overlay, reference quaternion.Quaternion, weight float64) quaternion.Quaternion {
	if !l.Additive {
		return base.Slerp(overlay, weight)
	}
	inverse := quaternion.New(reference.Dir().Scale(-1), reference.W())
	delta := inverse.Multiply(overlay)
	return base.Multiply(quaternion.Identity().Slerp(delta, weight)).Normalize()
}

func (l Layer) RotationFrames(base, overlay Frames[quaternion.Quaternion], duration float64, samples int) (Frames[quaternion.Quaternion], error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	if err := base.Validate(); err != nil {
		return nil, fmt.Errorf("base: %w", err)
	}
	if err := overlay.Validate(); err != nil {
		return nil, fmt.Errorf("overlay: %w", err)
	}
	if overlay[len(overlay)-1].Time() <= 0 {
		return nil, fmt.Errorf("overlay must end at a positive time")
	}
	return Bake(duration, samples, func(t float64) quaternion.Quaternion {
		a := base.At(t, quaternion.Quaternion.Slerp)
		u, w := l.At(t, overlay[len(overlay)-1].Time())
		if w == 0 {
			return a
		}
		return l.Rotation(a, overlay.At(u, quaternion.Quaternion.Slerp), overlay[0].Val(), w)
	})
}
