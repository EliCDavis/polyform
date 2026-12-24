package rig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/vector/vector3"
)

type Clip struct {
	Name     string
	Duration float64
}

type Track struct {
	Clip      Clip
	Rotations []quaternion.Quaternion
}

func (t Track) At(phase float64) quaternion.Quaternion {
	if len(t.Rotations) == 0 {
		return quaternion.Identity()
	}
	at := math.Max(0, math.Min(1, phase)) * float64(len(t.Rotations)-1)
	low := int(math.Floor(at))
	high := min(low+1, len(t.Rotations)-1)
	return t.Rotations[low].Slerp(t.Rotations[high], at-float64(low))
}

type Joint struct {
	Name     string
	Rest     trs.TRS
	Length   float64
	Motion   []Track
	Children []Joint
}

func Chain(name string, frames []trs.TRS) (Joint, error) {
	if len(frames) == 0 {
		return Joint{}, errors.New("a joint chain needs at least one frame")
	}

	// A frame at a corner faces between its two segments, not at the next joint.
	rests := make([]trs.TRS, len(frames))
	for i, frame := range frames {
		rests[i] = frame
		if i == len(frames)-1 {
			if i > 0 {
				rests[i] = frame.SetRotation(rests[i-1].Rotation())
			}
			continue
		}
		toNext := frames[i+1].Position().Sub(frame.Position())
		if toNext.Length() == 0 {
			return Joint{}, fmt.Errorf("frames %d and %d of chain %q share a position", i, i+1, name)
		}
		forward := frame.Rotation().Rotate(vector3.Forward[float64]())
		rests[i] = frame.SetRotation(quaternion.RotationTo(forward, toNext.Normalized()).Multiply(frame.Rotation()).Normalize())
	}

	var chain Joint
	for i := len(frames) - 1; i >= 0; i-- {
		joint := Joint{
			Name: fmt.Sprintf("%s.%d", name, i),
			Rest: rests[i],
		}
		if i < len(frames)-1 {
			joint.Length = frames[i].Position().Distance(frames[i+1].Position())
			joint.Children = []Joint{chain}
		}
		chain = joint
	}
	return chain, nil
}

func (j Joint) Flatten() (joints []Joint, parents []int) {
	var walk func(j Joint, parent int)
	walk = func(j Joint, parent int) {
		index := len(joints)
		joints = append(joints, j)
		parents = append(parents, parent)
		for _, child := range j.Children {
			walk(child, index)
		}
	}
	walk(j, -1)
	return joints, parents
}

func (j Joint) Count() int {
	count := 1
	for _, child := range j.Children {
		count += child.Count()
	}
	return count
}

func (j Joint) Bone() geometry.Line3D {
	start := j.Rest.Position()
	return geometry.NewLine3D(start, start.Add(j.Rest.Rotation().Rotate(vector3.Forward[float64]()).Scale(j.Length)))
}

func (j Joint) boneDistance(p vector3.Float64) float64 {
	bone := j.Bone()
	return bone.AtTime(bone.ClosestTimeOnLine(p)).Distance(p)
}

func (j Joint) deforming() []bool {
	joints, parents := j.Flatten()
	deforms := make([]bool, len(joints))
	for i, joint := range joints {
		deforms[i] = true
		if joint.Length != 0 || len(joint.Children) != 0 || parents[i] < 0 {
			continue
		}
		parent := joints[parents[i]]
		tip := parent.Bone().GetEndPoint()
		if parent.Length > 0 && tip.Distance(joint.Rest.Position()) <= 1e-6*(1+parent.Length) {
			deforms[i] = false
		}
	}
	return deforms
}

func (j Joint) Track(clip Clip) (Track, bool) {
	for _, track := range j.Motion {
		if track.Clip == clip {
			return track, true
		}
	}
	return Track{}, false
}

func (j Joint) Clips() []Clip {
	var clips []Clip
	joints, _ := j.Flatten()
	for _, joint := range joints {
		for _, track := range joint.Motion {
			seen := false
			for _, clip := range clips {
				seen = seen || clip == track.Clip
			}
			if !seen {
				clips = append(clips, track.Clip)
			}
		}
	}
	return clips
}

func (j Joint) Frames() []trs.TRS {
	joints, _ := j.Flatten()
	frames := make([]trs.TRS, len(joints))
	for i, joint := range joints {
		frames[i] = joint.Rest
	}
	return frames
}

func (j Joint) Lengths() []float64 {
	joints, _ := j.Flatten()
	lengths := make([]float64, len(joints))
	for i, joint := range joints {
		lengths[i] = joint.Length
	}
	return lengths
}

func (j Joint) LocalMatrices() []mat.Matrix4x4 {
	joints, parents := j.Flatten()
	locals := make([]mat.Matrix4x4, len(joints))
	for i, joint := range joints {
		locals[i] = joint.Rest.Matrix()
		if parents[i] >= 0 {
			locals[i] = joints[parents[i]].Rest.Inverse().Multiply(locals[i])
		}
	}
	return locals
}

func (j Joint) PoseMatrices(clip Clip, phase float64) []mat.Matrix4x4 {
	joints, parents := j.Flatten()
	locals := j.LocalMatrices()
	world := make([]mat.Matrix4x4, len(joints))
	skin := make([]mat.Matrix4x4, len(joints))
	for i, joint := range joints {
		world[i] = locals[i]
		if track, ok := joint.Track(clip); ok {
			turn := trs.New(vector3.Zero[float64](), track.At(phase), vector3.One[float64]())
			world[i] = world[i].Multiply(turn.Matrix())
		}
		if parents[i] >= 0 {
			world[i] = world[parents[i]].Multiply(world[i])
		}
		skin[i] = world[i].Multiply(joint.Rest.Inverse())
	}
	return skin
}

func (j Joint) Pose(m modeling.Mesh, clip Clip, phase float64) (modeling.Mesh, error) {
	matrices := j.PoseMatrices(clip, phase)
	skin, err := ReadSkin(m)
	if err == nil {
		err = skin.Validate(len(matrices))
	}
	if err != nil {
		return m, fmt.Errorf("can't pose mesh: %w", err)
	}

	posed := m.ModifyFloat3Attribute(modeling.PositionAttribute, func(v int, p vector3.Float64) vector3.Float64 {
		out := vector3.Zero[float64]()
		for _, influence := range skin[v] {
			out = out.Add(matrices[influence.Joint].MulPosition(p).Scale(influence.Weight))
		}
		return out
	})
	if !m.HasFloat3Attribute(modeling.NormalAttribute) {
		return posed, nil
	}
	return posed.ModifyFloat3Attribute(modeling.NormalAttribute, func(v int, n vector3.Float64) vector3.Float64 {
		out := vector3.Zero[float64]()
		for _, influence := range skin[v] {
			matrix := matrices[influence.Joint]
			turned := matrix.MulPosition(n).Sub(matrix.MulPosition(vector3.Zero[float64]()))
			out = out.Add(turned.Scale(influence.Weight))
		}
		return out.Normalized()
	}), nil
}

func (j Joint) AnimateChain(clip Clip, angles []float64, axis vector3.Float64, falloff float64) (Joint, error) {
	if axis.Length() == 0 {
		return j, errors.New("axis has no length")
	}

	bones := 0
	for joint := j; ; joint = joint.Children[0] {
		if _, taken := joint.Track(clip); taken {
			return j, fmt.Errorf("joint %q is already animated in clip %q", joint.Name, clip.Name)
		}
		if bones > 0 && joint.Length == 0 && len(joint.Children) == 0 {
			break
		}
		bones++
		if len(joint.Children) == 0 {
			break
		}
	}

	falloff = math.Max(-1, math.Min(1, falloff))
	return j.animateChain(clip, angles, axis, falloff, 0, bones), nil
}

func (j Joint) animateChain(clip Clip, angles []float64, axis vector3.Float64, falloff float64, bone, bones int) Joint {
	if bone >= bones {
		return j
	}

	share := 1.
	if bones > 1 {
		share = 1 + falloff*(2*float64(bone)/float64(bones-1)-1)
	}
	rotations := make([]quaternion.Quaternion, len(angles))
	for i, angle := range angles {
		rotations[i] = quaternion.FromTheta(angle*share/float64(bones), axis)
	}

	out := j
	if share != 0 {
		out.Motion = append(slices.Clone(j.Motion), Track{Clip: clip, Rotations: rotations})
	}
	if len(j.Children) > 0 {
		out.Children = slices.Clone(j.Children)
		out.Children[0] = j.Children[0].animateChain(clip, angles, axis, falloff, bone+1, bones)
	}
	return out
}

func (j Joint) LayerClip(base, overlay, dst Clip, layer animation.Layer, mask []string, count int) (Joint, error) {
	if err := layer.Validate(); err != nil {
		return Joint{}, err
	}
	for _, clip := range []Clip{base, overlay, dst} {
		if clip.Name == "" || !(clip.Duration > 0) || math.IsInf(clip.Duration, 0) {
			return Joint{}, fmt.Errorf("expected a named clip with positive finite duration, got %q (%g seconds)", clip.Name, clip.Duration)
		}
	}
	if count < 2 {
		return Joint{}, fmt.Errorf("expected at least two samples, got %d", count)
	}
	selected := make(map[string]bool, len(mask))
	for _, name := range mask {
		selected[name] = false
	}
	joints, _ := j.Flatten()
	foundBase, foundOverlay := false, false
	for _, joint := range joints {
		if _, ok := selected[joint.Name]; ok {
			selected[joint.Name] = true
		}
		for _, track := range joint.Motion {
			if track.Clip.Name == dst.Name {
				return Joint{}, fmt.Errorf("clip %q already exists", dst.Name)
			}
			if track.Clip == base {
				foundBase = true
			}
			if track.Clip == overlay && (len(selected) == 0 || selected[joint.Name]) {
				foundOverlay = true
			}
		}
	}
	for _, name := range mask {
		if !selected[name] {
			return Joint{}, fmt.Errorf("unknown joint %q in overlay mask", name)
		}
	}
	if !foundBase {
		return Joint{}, fmt.Errorf("no tracks for base clip %q (%g seconds)", base.Name, base.Duration)
	}
	if !foundOverlay {
		return Joint{}, fmt.Errorf("no selected tracks for overlay clip %q (%g seconds)", overlay.Name, overlay.Duration)
	}
	var visit func(Joint) Joint
	visit = func(joint Joint) Joint {
		a, hasA := joint.Track(base)
		b, hasB := joint.Track(overlay)
		hasB = hasB && (len(selected) == 0 || selected[joint.Name])
		if hasA || hasB {
			rotations := make([]quaternion.Quaternion, count)
			for i := range rotations {
				t := dst.Duration * (float64(i) / float64(count-1))
				r := a.At(t / base.Duration)
				if hasB {
					u, w := layer.At(t, overlay.Duration)
					if w != 0 {
						r = layer.Rotation(r, b.At(u/overlay.Duration), quaternion.Identity(), w)
					}
				}
				rotations[i] = r
			}
			joint.Motion = append(slices.Clone(joint.Motion), Track{Clip: dst, Rotations: rotations})
		}
		joint.Children = slices.Clone(joint.Children)
		for i, c := range joint.Children {
			joint.Children[i] = visit(c)
		}
		return joint
	}
	return visit(j), nil
}

func (j Joint) withChildren(added map[int][]Joint, next *int) Joint {
	index := *next
	*next++
	out := j
	out.Children = make([]Joint, len(j.Children), len(j.Children)+len(added[index]))
	for i, c := range j.Children {
		out.Children[i] = c.withChildren(added, next)
	}
	out.Children = append(out.Children, added[index]...)
	return out
}

func (j Joint) Attach(children ...Joint) (Joint, error) {
	joints, _ := j.Flatten()
	added := make(map[int][]Joint)
	for _, child := range children {
		nearest := 0
		nearestDist := math.Inf(1)
		for i, joint := range joints {
			dist := joint.Rest.Position().DistanceSquared(child.Rest.Position())
			if dist < nearestDist {
				nearest = i
				nearestDist = dist
			}
		}
		added[nearest] = append(added[nearest], child)
	}
	next := 0
	out := j.withChildren(added, &next)

	joints, _ = out.Flatten()
	names := make(map[string]struct{}, len(joints))
	for _, joint := range joints {
		if _, taken := names[joint.Name]; taken {
			return Joint{}, fmt.Errorf("two joints are named %q", joint.Name)
		}
		names[joint.Name] = struct{}{}
	}
	return out, nil
}

func (j Joint) Mirror(normal vector3.Float64, find, replace string) (Joint, error) {
	if normal.Length() == 0 {
		return Joint{}, errors.New("mirror normal has no length")
	}
	return j.mirror(normal.Normalized(), find, replace), nil
}

func (j Joint) mirror(normal vector3.Float64, find, replace string) Joint {
	rotation := j.Rest.Rotation()
	up := rotation.Rotate(vector3.Up[float64]()).Reflect(normal)
	forward := rotation.Rotate(vector3.Forward[float64]()).Reflect(normal)
	right := up.Cross(forward)

	out := Joint{
		Name: j.Name,
		Rest: trs.New(
			j.Rest.Position().Reflect(normal),
			quaternion.FromMatrix(mat.Matrix4x4{
				X00: right.X(), X01: up.X(), X02: forward.X(),
				X10: right.Y(), X11: up.Y(), X12: forward.Y(),
				X20: right.Z(), X21: up.Z(), X22: forward.Z(),
				X33: 1,
			}).Normalize(),
			j.Rest.Scale(),
		),
		Length:   j.Length,
		Motion:   make([]Track, len(j.Motion)),
		Children: make([]Joint, len(j.Children)),
	}
	if find != "" {
		out.Name = strings.ReplaceAll(j.Name, find, replace)
	}

	// The mirrored frame flips its own X, so local rotations flip about X.
	for i, track := range j.Motion {
		rotations := make([]quaternion.Quaternion, len(track.Rotations))
		for r, q := range track.Rotations {
			rotations[r] = quaternion.New(vector3.New(q.Dir().X(), -q.Dir().Y(), -q.Dir().Z()), q.W())
		}
		out.Motion[i] = Track{Clip: track.Clip, Rotations: rotations}
	}

	for i, child := range j.Children {
		out.Children[i] = child.mirror(normal, find, replace)
	}
	return out
}
