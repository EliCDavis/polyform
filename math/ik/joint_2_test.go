package ik_test

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/ik"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJoint2Solver_Solve(t *testing.T) {
	tests := map[string]struct {
		solver  ik.Joint2Solver
		joint   vector3.Float64
		end     vector3.Float64
		reaches bool
	}{
		"right angle": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(5., 0., 0.),
				Bend:             vector3.New(0., 1., 0.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint:   vector3.New(1.8, 2.4, 0.),
			end:     vector3.New(5., 0., 0.),
			reaches: true,
		},
		"bends the other way": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(5., 0., 0.),
				Bend:             vector3.New(0., -1., 0.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint:   vector3.New(1.8, -2.4, 0.),
			end:     vector3.New(5., 0., 0.),
			reaches: true,
		},
		"slanted, unnormalized bend off the origin": {
			solver: ik.Joint2Solver{
				Anchor:           vector3.New(1., 2., 3.),
				Target:           vector3.New(6., 2., 3.),
				Bend:             vector3.New(-7., 0., 20.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint:   vector3.New(2.8, 2., 5.4),
			end:     vector3.New(6., 2., 3.),
			reaches: true,
		},
		"obtuse at the anchor": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(3., 0., 0.),
				Bend:             vector3.New(0., 1., 0.),
				AnchorBoneLength: 4,
				TargetBoneLength: 6,
			},
			joint:   vector3.New(-11./6., math.Sqrt(16-121./36.), 0.),
			end:     vector3.New(3., 0., 0.),
			reaches: true,
		},
		"too far straightens": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(0., -10., 0.),
				Bend:             vector3.New(0., 0., 1.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint: vector3.New(0., -3., 0.),
			end:   vector3.New(0., -7., 0.),
		},
		"too close with a longer anchor bone folds back": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(0.5, 0., 0.),
				Bend:             vector3.New(0., 1., 0.),
				AnchorBoneLength: 5,
				TargetBoneLength: 3,
			},
			joint: vector3.New(5., 0., 0.),
			end:   vector3.New(2., 0., 0.),
		},
		"too close with a longer target bone folds back": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(0.5, 0., 0.),
				Bend:             vector3.New(0., 1., 0.),
				AnchorBoneLength: 3,
				TargetBoneLength: 5,
			},
			joint: vector3.New(-3., 0., 0.),
			end:   vector3.New(2., 0., 0.),
		},
		"straight ignores a parallel bend": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(0., -10., 0.),
				Bend:             vector3.New(0., -1., 0.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint: vector3.New(0., -3., 0.),
			end:   vector3.New(0., -7., 0.),
		},
		"exactly at full reach needs no bend": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(7., 0., 0.),
				AnchorBoneLength: 3,
				TargetBoneLength: 4,
			},
			joint:   vector3.New(3., 0., 0.),
			end:     vector3.New(7., 0., 0.),
			reaches: true,
		},
		"folded needs no bend": {
			solver: ik.Joint2Solver{
				Target:           vector3.New(0.5, 0., 0.),
				AnchorBoneLength: 5,
				TargetBoneLength: 3,
			},
			joint: vector3.New(5., 0., 0.),
			end:   vector3.New(2., 0., 0.),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			solution, err := tc.solver.Solve()
			require.NoError(t, err)
			assert.InDelta(t, 0, solution.Joint.Distance(tc.joint), 1e-9, "joint %v", solution.Joint)
			assert.InDelta(t, 0, solution.End.Distance(tc.end), 1e-9, "end %v", solution.End)
			assert.InDelta(t, tc.solver.AnchorBoneLength, tc.solver.Anchor.Distance(solution.Joint), 1e-9)
			assert.InDelta(t, tc.solver.TargetBoneLength, solution.Joint.Distance(solution.End), 1e-9)
			assert.Equal(t, tc.reaches, tc.solver.TargetWithinDomain())
		})
	}
}

func TestJoint2Solver_SolveErrors(t *testing.T) {
	valid := ik.Joint2Solver{
		Target:           vector3.New(1., 0., 0.),
		Bend:             vector3.New(0., 1., 0.),
		AnchorBoneLength: 1,
		TargetBoneLength: 1,
	}
	tests := map[string]struct {
		change func(s *ik.Joint2Solver)
		err    string
	}{
		"zero anchor bone": {
			change: func(s *ik.Joint2Solver) { s.AnchorBoneLength = 0 },
			err:    "bone lengths must be positive, got 0 and 1",
		},
		"negative target bone": {
			change: func(s *ik.Joint2Solver) { s.TargetBoneLength = -2 },
			err:    "bone lengths must be positive, got 1 and -2",
		},
		"target on anchor": {
			change: func(s *ik.Joint2Solver) { s.Target = s.Anchor },
			err:    "target is on the anchor",
		},
		"no bend": {
			change: func(s *ik.Joint2Solver) { s.Bend = vector3.Zero[float64]() },
			err:    "bend direction is zero",
		},
		"bend along target": {
			change: func(s *ik.Joint2Solver) { s.Bend = vector3.New(-2., 0., 0.) },
			err:    "bend direction is parallel to the target direction",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			solver := valid
			tc.change(&solver)
			_, err := solver.Solve()
			assert.EqualError(t, err, tc.err)
		})
	}
}
