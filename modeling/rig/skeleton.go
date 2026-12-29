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

// Every channel is relative to the joint's rest pose, along the joint's own axes.
type Track struct {
	Clip         Clip
	Translations animation.Frames[vector3.Float64]
	Rotations    animation.Frames[quaternion.Quaternion]
	Scales       animation.Frames[vector3.Float64]
}

func (t Track) At(time float64) trs.TRS {
	local := trs.Identity()
	if len(t.Translations) > 0 {
		local = local.SetTranslation(t.Translations.At(time, vector3.Lerp[float64]))
	}
	if len(t.Rotations) > 0 {
		local = local.SetRotation(t.Rotations.At(time, quaternion.Quaternion.Slerp))
	}
	if len(t.Scales) > 0 {
		local = local.SetScale(t.Scales.At(time, vector3.Lerp[float64]))
	}
	return local
}

func (t Track) Validate() error {
	var translations, rotations, scales error
	if len(t.Translations) > 0 {
		translations = t.Translations.Validate()
	}
	if len(t.Rotations) > 0 {
		rotations = t.Rotations.Validate()
	}
	if len(t.Scales) > 0 {
		scales = t.Scales.Validate()
	}
	return errors.Join(translations, rotations, scales)
}

func (t Track) merge(other Track) (Track, error) {
	if len(t.Translations) > 0 && len(other.Translations) > 0 ||
		len(t.Rotations) > 0 && len(other.Rotations) > 0 ||
		len(t.Scales) > 0 && len(other.Scales) > 0 {
		return t, fmt.Errorf("already animated in clip %q", t.Clip.Name)
	}
	return Track{
		Clip:         t.Clip,
		Translations: slices.Concat(t.Translations, other.Translations),
		Rotations:    slices.Concat(t.Rotations, other.Rotations),
		Scales:       slices.Concat(t.Scales, other.Scales),
	}, nil
}

// The mirrored frame flips its own X, so local offsets and turns flip about X.
func (t Track) mirror() Track {
	return Track{
		Clip:         t.Clip,
		Translations: t.Translations.Map(vector3.Float64.FlipX),
		Rotations: t.Rotations.Map(func(q quaternion.Quaternion) quaternion.Quaternion {
			return quaternion.New(q.Dir().FlipY().FlipZ(), q.W())
		}),
		Scales: t.Scales,
	}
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

func (j Joint) At(index int) (Joint, error) {
	joints, _ := j.Flatten()
	if index < 0 || index >= len(joints) {
		return Joint{}, fmt.Errorf("no joint %d in %q, which has %d", index, j.Name, len(joints))
	}
	return joints[index], nil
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

func (j Joint) AddTrack(track Track) (Joint, error) {
	if err := track.Validate(); err != nil {
		return j, fmt.Errorf("joint %q: %w", j.Name, err)
	}
	motion := slices.Clone(j.Motion)
	at := slices.IndexFunc(motion, func(t Track) bool { return t.Clip == track.Clip })
	if at < 0 {
		j.Motion = append(motion, track)
		return j, nil
	}
	merged, err := motion[at].merge(track)
	if err != nil {
		return j, fmt.Errorf("joint %q: %w", j.Name, err)
	}
	motion[at] = merged
	j.Motion = motion
	return j, nil
}

// Tracks are keyed by joint index, in Flatten order.
func (j Joint) AddTracks(tracks map[int]Track) (Joint, error) {
	next := 0
	return j.addTracks(tracks, &next)
}

func (j Joint) addTracks(tracks map[int]Track, next *int) (Joint, error) {
	track, ok := tracks[*next]
	*next++
	out := j
	if ok {
		var err error
		if out, err = j.AddTrack(track); err != nil {
			return j, err
		}
	}
	out.Children = make([]Joint, len(j.Children))
	for i, child := range j.Children {
		var err error
		if out.Children[i], err = child.addTracks(tracks, next); err != nil {
			return j, err
		}
	}
	return out, nil
}

func (j Joint) Clips() []Clip {
	var clips []Clip
	joints, _ := j.Flatten()
	for _, joint := range joints {
		for _, track := range joint.Motion {
			if !slices.Contains(clips, track.Clip) {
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

func (j Joint) WorldMatrices(clip Clip, time float64) []mat.Matrix4x4 {
	joints, parents := j.Flatten()
	world := j.LocalMatrices()
	for i, joint := range joints {
		if track, ok := joint.Track(clip); ok {
			world[i] = world[i].Multiply(track.At(time).Matrix())
		}
		if parents[i] >= 0 {
			world[i] = world[parents[i]].Multiply(world[i])
		}
	}
	return world
}

func (j Joint) PoseMatrices(clip Clip, phase float64) []mat.Matrix4x4 {
	skin := j.WorldMatrices(clip, phase*clip.Duration)
	for i, rest := range j.Frames() {
		skin[i] = skin[i].Multiply(rest.Inverse())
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
		return skin[v].move(p, matrices)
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

	out := Joint{
		Name: j.Name,
		Rest: trs.New(
			j.Rest.Position().Reflect(normal),
			quaternion.FromMatrix(mat.MatFromDirs(up, forward, vector3.Zero[float64]())),
			j.Rest.Scale(),
		),
		Length:   j.Length,
		Motion:   make([]Track, len(j.Motion)),
		Children: make([]Joint, len(j.Children)),
	}
	if find != "" {
		out.Name = strings.ReplaceAll(j.Name, find, replace)
	}

	for i, track := range j.Motion {
		out.Motion[i] = track.mirror()
	}

	for i, child := range j.Children {
		out.Children[i] = child.mirror(normal, find, replace)
	}
	return out
}
