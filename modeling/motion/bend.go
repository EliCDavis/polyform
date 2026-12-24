package motion

import (
	"slices"

	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
)

type Bend struct {
	Angle   animation.Curve
	Axis    vector3.Float64
	Falloff float64
}

func (b Bend) Apply(chain rig.Joint, clip rig.Clip) (rig.Joint, error) {
	var joints []rig.Joint
	for joint := chain; ; joint = joint.Children[0] {
		joints = append(joints, joint)
		if len(joint.Children) == 0 {
			break
		}
	}

	bones := len(joints)
	if bones > 1 && joints[bones-1].Length == 0 {
		bones--
	}

	for i := len(joints) - 1; i >= 0; i-- {
		joint := &joints[i]
		if i+1 < len(joints) {
			joint.Children = slices.Clone(joint.Children)
			joint.Children[0] = joints[i+1]
		}
		if share := b.share(i, bones); share != 0 {
			rotations, err := b.Angle.AngleAxis(b.Axis, 0, share)
			if err != nil {
				return chain, err
			}
			if *joint, err = joint.AddTrack(rig.Track{Clip: clip, Rotations: rotations}); err != nil {
				return chain, err
			}
		}
	}
	return joints[0], nil
}

func (b Bend) share(bone, bones int) float64 {
	if bone >= bones {
		return 0
	}
	if bones == 1 {
		return 1
	}
	falloff := scalar.Clamp(b.Falloff, -1, 1)
	return (1 + falloff*(2*float64(bone)/float64(bones-1)-1)) / float64(bones)
}
