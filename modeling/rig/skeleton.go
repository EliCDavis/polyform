package rig

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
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

	// A frame at a corner faces between its two segments, so each is turned
	// the rest of the way to put the next joint on its +Z.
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

func (j Joint) Track(clip Clip) ([]quaternion.Quaternion, bool) {
	for _, track := range j.Motion {
		if track.Clip == clip {
			return track.Rotations, true
		}
	}
	return nil, false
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

func LocalMatrices(joints []Joint, parents []int) []mat.Matrix4x4 {
	locals := make([]mat.Matrix4x4, len(joints))
	for i, joint := range joints {
		locals[i] = joint.Rest.Matrix()
		if parents[i] >= 0 {
			locals[i] = joints[parents[i]].Rest.Inverse().Multiply(locals[i])
		}
	}
	return locals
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

func Attach(parent Joint, children ...Joint) (Joint, error) {
	joints, _ := parent.Flatten()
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
	out := parent.withChildren(added, &next)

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

func reflect(v, normal vector3.Float64) vector3.Float64 {
	return v.Sub(normal.Scale(2 * v.Dot(normal)))
}

func Mirror(j Joint, normal vector3.Float64, find, replace string) (Joint, error) {
	if normal.Length() == 0 {
		return Joint{}, errors.New("mirror normal has no length")
	}
	return j.mirror(normal.Normalized(), find, replace), nil
}

func (j Joint) mirror(normal vector3.Float64, find, replace string) Joint {
	rotation := j.Rest.Rotation()
	up := reflect(rotation.Rotate(vector3.Up[float64]()), normal)
	forward := reflect(rotation.Rotate(vector3.Forward[float64]()), normal)
	right := up.Cross(forward)

	out := Joint{
		Name: j.Name,
		Rest: trs.New(
			reflect(j.Rest.Position(), normal),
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
