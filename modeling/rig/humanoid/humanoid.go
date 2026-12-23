// Package humanoid maps an existing rig to anatomical roles. It imposes no
// naming scheme on the skeleton and leaves helper joints intact.
package humanoid

import (
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
)

type Role string

const (
	Pelvis        Role = "pelvis"
	Spine         Role = "spine"
	Chest         Role = "chest"
	Neck          Role = "neck"
	Head          Role = "head"
	LeftClavicle  Role = "clavicle.L"
	RightClavicle Role = "clavicle.R"
	LeftUpperArm  Role = "upperArm.L"
	RightUpperArm Role = "upperArm.R"
	LeftForearm   Role = "forearm.L"
	RightForearm  Role = "forearm.R"
	LeftHand      Role = "hand.L"
	RightHand     Role = "hand.R"
	LeftThigh     Role = "thigh.L"
	RightThigh    Role = "thigh.R"
	LeftShin      Role = "shin.L"
	RightShin     Role = "shin.R"
	LeftFoot      Role = "foot.L"
	RightFoot     Role = "foot.R"
)

// Map is a partial, one-to-one mapping. Extra roles such as hocks are allowed.
type Map map[Role]string

type Skeleton struct{ bindings map[Role]rig.Joint }

func Bind(root rig.Joint, mapping Map) (Skeleton, error) {
	joints, _ := root.Flatten()
	byName := make(map[string]rig.Joint, len(joints))
	for _, j := range joints {
		if _, ok := byName[j.Name]; ok {
			return Skeleton{}, fmt.Errorf("duplicate joint %q", j.Name)
		}
		byName[j.Name] = j
	}
	h := Skeleton{bindings: make(map[Role]rig.Joint, len(mapping))}
	for role, name := range mapping {
		joint, ok := byName[name]
		if !ok || role == "" || name == "" {
			return Skeleton{}, fmt.Errorf("invalid humanoid binding %q to %q", role, name)
		}
		h.bindings[role] = joint
		delete(byName, name)
	}
	return h, nil
}

func (s Skeleton) Joint(role Role) (rig.Joint, bool) {
	j, ok := s.bindings[role]
	return j, ok
}

// Turn specifies a relative rotation in degrees about a bind-space axis.
// Local uses the bone's own frame instead (for reproducing authored keys).
type Turn struct {
	Role    Role
	Axis    vector3.Float64
	Degrees float64
	Local   bool
}

// Rotations returns local joint deltas. Turns on the same role compose in
// supplied order, each about an axis in the unturned frame.
func (s Skeleton) Rotations(turns ...Turn) (map[string]quaternion.Quaternion, error) {
	out := make(map[string]quaternion.Quaternion)
	for _, t := range turns {
		j, ok := s.Joint(t.Role)
		if !ok {
			return nil, fmt.Errorf("unmapped role %q", t.Role)
		}
		axis := t.Axis
		if n := axis.Length(); !(n > 0) || math.IsInf(n, 0) || math.IsNaN(t.Degrees) || math.IsInf(t.Degrees, 0) {
			return nil, fmt.Errorf("invalid turn on %q", t.Role)
		}
		if !t.Local {
			q := j.Rest.Rotation()
			axis = quaternion.New(q.Dir().Scale(-1), q.W()).Rotate(axis)
		}
		rot := quaternion.FromTheta(t.Degrees*(math.Pi/180), axis)
		if prev, ok := out[j.Name]; ok {
			rot = rot.Multiply(prev)
		}
		out[j.Name] = rot
	}
	return out, nil
}
