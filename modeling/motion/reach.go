package motion

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/ik"
	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
)

type Reach struct {
	End       rig.Joint
	Positions animation.Frames[vector3.Float64]
	Rotations animation.Frames[quaternion.Quaternion]
	Bend      vector3.Float64
}

func (r Reach) Apply(skeleton rig.Joint, clip rig.Clip) (rig.Joint, error) {
	if err := r.Positions.Validate(); err != nil {
		return skeleton, fmt.Errorf("positions: %w", err)
	}
	if len(r.Rotations) > 0 {
		if err := r.Rotations.Validate(); err != nil {
			return skeleton, fmt.Errorf("rotations: %w", err)
		}
	}
	l, err := r.limb(skeleton, clip)
	if err != nil {
		return skeleton, err
	}

	var upper, lower, end animation.Frames[quaternion.Quaternion]
	for _, time := range r.times(l, clip) {
		turns, err := r.solve(l, skeleton.WorldMatrices(clip, time), time)
		if err != nil {
			return skeleton, fmt.Errorf("reaching with %q at %g seconds: %w", r.End.Name, time, err)
		}
		upper = append(upper, animation.NewFrame(time, l.local(l.upper, turns.parent, turns.upper)))
		lower = append(lower, animation.NewFrame(time, l.local(l.lower, turns.upper, turns.lower)))
		if len(r.Rotations) > 0 {
			end = append(end, animation.NewFrame(time, l.local(l.end, turns.lower, r.Rotations.At(time, quaternion.Quaternion.Slerp))))
		}
	}

	tracks := map[int]rig.Track{
		l.upper: {Clip: clip, Rotations: upper},
		l.lower: {Clip: clip, Rotations: lower},
	}
	if len(end) > 0 {
		tracks[l.end] = rig.Track{Clip: clip, Rotations: end}
	}
	return skeleton.AddTracks(tracks)
}

type limb struct {
	joints            []rig.Joint
	parents           []int
	upper, lower, end int
	bend              vector3.Float64
	hinge             vector3.Float64
}

func (r Reach) limb(skeleton rig.Joint, clip rig.Clip) (limb, error) {
	l := limb{bend: r.Bend}
	l.joints, l.parents = skeleton.Flatten()
	l.end = slices.IndexFunc(l.joints, func(j rig.Joint) bool { return j.Name == r.End.Name })
	if l.end < 0 {
		return l, fmt.Errorf("the skeleton has no joint named %q", r.End.Name)
	}
	l.lower = l.boneAbove(l.end)
	if l.lower >= 0 {
		l.upper = l.boneAbove(l.lower)
	}
	if l.lower < 0 || l.upper < 0 {
		return l, fmt.Errorf("joint %q needs two bones above it", r.End.Name)
	}
	for i := l.end; ; i = l.parents[i] {
		if _, animated := l.joints[i].Track(clip); animated {
			return l, fmt.Errorf("joint %q is already animated in clip %q", l.joints[i].Name, clip.Name)
		}
		if i == l.upper {
			break
		}
	}

	forward := l.at(l.end).Sub(l.at(l.upper)).Normalized()
	if l.bend.Length() == 0 {
		knee := l.at(l.lower).Sub(l.at(l.upper))
		l.bend = knee.Sub(forward.Scale(knee.Dot(forward)))
		if !(l.bend.Length() > 1e-6*knee.Length()) {
			return l, fmt.Errorf("the limb ending at %q is straight at rest and needs a bend direction", r.End.Name)
		}
	}
	l.bend = l.bend.Normalized()
	l.hinge = forward.Cross(l.bend)
	if !(l.hinge.Length() > 1e-6) {
		return l, fmt.Errorf("the bend direction runs along the limb ending at %q", r.End.Name)
	}
	return l, nil
}

// Attach parents a chain to the end marker of another, so a limb can hold several joints at one point.
func (l limb) boneAbove(joint int) int {
	at := l.at(joint)
	for i := l.parents[joint]; i >= 0; i = l.parents[i] {
		if l.at(i).Distance(at) > 1e-6*(1+l.joints[i].Length) {
			return i
		}
	}
	return -1
}

func (l limb) at(joint int) vector3.Float64 {
	return l.joints[joint].Rest.Position()
}

func (l limb) turn(from, to, hinge, restFrom, restTo vector3.Float64) quaternion.Quaternion {
	rest := l.frame(restTo.Sub(restFrom), l.hinge)
	return l.frame(to.Sub(from), hinge).Multiply(rest.Conjugate())
}

func (l limb) frame(bone, hinge vector3.Float64) quaternion.Quaternion {
	forward := bone.Normalized()
	up := hinge.Sub(forward.Scale(hinge.Dot(forward))).Normalized()
	return quaternion.FromMatrix(mat.MatFromDirs(up, forward, vector3.Zero[float64]()))
}

func (l limb) local(joint int, parentTurn, turn quaternion.Quaternion) quaternion.Quaternion {
	rest := l.joints[joint].Rest.Rotation()
	return rest.Conjugate().Multiply(parentTurn.Conjugate()).Multiply(turn).Multiply(rest).Normalize()
}

const longestKeyGap = 1. / 30

// Everything above the limb moves its root, so the limb is keyed wherever they are.
// Turns blended between far apart keys swing the end off its path.
func (r Reach) times(l limb, clip rig.Clip) []float64 {
	times := slices.Concat(r.Positions.Times(), r.Rotations.Times())
	for i := l.parents[l.upper]; i >= 0; i = l.parents[i] {
		if track, ok := l.joints[i].Track(clip); ok {
			times = slices.Concat(times, track.Translations.Times(), track.Rotations.Times(), track.Scales.Times())
		}
	}
	slices.Sort(times)
	times = slices.CompactFunc(times, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })

	filled := times[:1:1]
	for i, end := range times[1:] {
		start := times[i]
		steps := math.Ceil((end - start) / longestKeyGap)
		for step := 1.; step < steps; step++ {
			filled = append(filled, scalar.Lerp(start, end, step/steps))
		}
		filled = append(filled, end)
	}
	return filled
}

type turns struct {
	parent, upper, lower quaternion.Quaternion
}

func (r Reach) solve(l limb, world []mat.Matrix4x4, time float64) (turns, error) {
	out := turns{parent: quaternion.Identity()}
	if parent := l.parents[l.upper]; parent >= 0 {
		posed, err := trs.FromMatrix(world[parent])
		if err != nil {
			return out, err
		}
		out.parent = posed.Rotation().Multiply(l.joints[parent].Rest.Rotation().Conjugate())
	}
	for _, joint := range []int{l.upper, l.lower} {
		posed, err := trs.FromMatrix(world[joint])
		scale := posed.Scale().Abs()
		if err != nil || scale.MaxComponent()-scale.MinComponent() > 1e-6*scale.MaxComponent() {
			return out, fmt.Errorf("joint %q is scaled unevenly, which changes the limb's length as it turns", l.joints[joint].Name)
		}
	}

	origin := vector3.Zero[float64]()
	root := world[l.upper].MulPosition(origin)
	knee := world[l.lower].MulPosition(origin)
	solver := ik.Joint2Solver{
		Anchor:           root,
		Target:           r.Positions.At(time, vector3.Lerp[float64]),
		Bend:             out.parent.Rotate(l.bend),
		AnchorBoneLength: root.Distance(knee),
		TargetBoneLength: knee.Distance(world[l.end].MulPosition(origin)),
	}
	solution, err := solver.Solve()
	if err != nil {
		return out, err
	}
	hinge := solution.End.Sub(root).Normalized().Cross(solver.Bend)
	if !(hinge.Length() > 1e-9) {
		return out, fmt.Errorf("the bend direction runs along the limb")
	}
	out.upper = l.turn(root, solution.Joint, hinge, l.at(l.upper), l.at(l.lower))
	out.lower = l.turn(solution.Joint, solution.End, hinge, l.at(l.lower), l.at(l.end))
	return out, nil
}
