package ik

import (
	"errors"
	"fmt"
	"math"

	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/vector/vector3"
)

// Resources
//  * https://www.ryanjuckett.com/analytic-two-bone-ik-in-2d/
//  * https://theorangeduck.com/page/simple-two-joint
//

type Joint2Solver struct {
	Anchor           vector3.Float64
	Target           vector3.Float64
	Bend             vector3.Float64
	AnchorBoneLength float64
	TargetBoneLength float64
}

type Joint2Solution struct {
	Joint vector3.Float64
	End   vector3.Float64
}

// Whether or not our target can actually be achieved given the bone lengths
func (s Joint2Solver) TargetWithinDomain() bool {
	dist := s.Anchor.Distance(s.Target)
	if dist > s.AnchorBoneLength+s.TargetBoneLength {
		return false
	}

	if dist < math.Abs(s.AnchorBoneLength-s.TargetBoneLength) {
		return false
	}

	return true
}

// A target outside the domain is reached toward as far as the bones allow.
func (s Joint2Solver) Solve() (Joint2Solution, error) {
	if !(s.AnchorBoneLength > 0) || !(s.TargetBoneLength > 0) {
		return Joint2Solution{}, fmt.Errorf("bone lengths must be positive, got %g and %g", s.AnchorBoneLength, s.TargetBoneLength)
	}

	toTarget := s.Target.Sub(s.Anchor)
	if toTarget.Length() == 0 {
		return Joint2Solution{}, errors.New("target is on the anchor")
	}
	forward := toTarget.Normalized()

	a, b := s.AnchorBoneLength, s.TargetBoneLength
	shortest, longest := math.Abs(a-b), a+b
	reach := scalar.Clamp(toTarget.Length(), shortest, longest)
	along := (a*a + reach*reach - b*b) / (2 * reach)
	solution := Joint2Solution{
		Joint: s.Anchor.Add(forward.Scale(along)),
		End:   s.Anchor.Add(forward.Scale(reach)),
	}
	if reach == shortest || reach == longest {
		return solution, nil
	}

	if s.Bend.Length() == 0 {
		return Joint2Solution{}, errors.New("bend direction is zero")
	}
	bend := s.Bend.Normalized()
	side := bend.Sub(forward.Scale(bend.Dot(forward)))
	if side.Length() < 1e-9 {
		return Joint2Solution{}, errors.New("bend direction is parallel to the target direction")
	}

	height := math.Sqrt(max(0, a*a-along*along))
	solution.Joint = solution.Joint.Add(side.Normalized().Scale(height))
	return solution, nil
}
