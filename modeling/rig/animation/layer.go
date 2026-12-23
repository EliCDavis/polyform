package animation

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/quaternion"
	motion "github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
)

// LayerClip adds an independent baked clip to a copy of the skeleton.
// Mask selects exact joint names on the overlay. Untracked joints keep their base motion.
func LayerClip(root rig.Joint, base, overlay, dst rig.Clip, layer motion.Layer, mask []string, count int) (rig.Joint, error) {
	if err := layer.Validate(); err != nil {
		return rig.Joint{}, err
	}
	for _, clip := range []rig.Clip{base, overlay, dst} {
		if clip.Name == "" || !(clip.Duration > 0) || math.IsInf(clip.Duration, 0) {
			return rig.Joint{}, fmt.Errorf("expected a named clip with positive finite duration, got %q (%g seconds)", clip.Name, clip.Duration)
		}
	}
	if count < 2 {
		return rig.Joint{}, fmt.Errorf("expected at least two samples, got %d", count)
	}
	selected := make(map[string]bool, len(mask))
	for _, name := range mask {
		selected[name] = false
	}
	joints, _ := root.Flatten()
	foundBase, foundOverlay := false, false
	for _, j := range joints {
		if _, ok := selected[j.Name]; ok {
			selected[j.Name] = true
		}
		for _, track := range j.Motion {
			if track.Clip.Name == dst.Name {
				return rig.Joint{}, fmt.Errorf("clip %q already exists", dst.Name)
			}
			if track.Clip == base {
				foundBase = true
			}
			if track.Clip == overlay && (len(selected) == 0 || selected[j.Name]) {
				foundOverlay = true
			}
		}
	}
	for _, name := range mask {
		if !selected[name] {
			return rig.Joint{}, fmt.Errorf("unknown joint %q in overlay mask", name)
		}
	}
	if !foundBase {
		return rig.Joint{}, fmt.Errorf("no tracks for base clip %q (%g seconds)", base.Name, base.Duration)
	}
	if !foundOverlay {
		return rig.Joint{}, fmt.Errorf("no selected tracks for overlay clip %q (%g seconds)", overlay.Name, overlay.Duration)
	}
	var visit func(rig.Joint) rig.Joint
	visit = func(j rig.Joint) rig.Joint {
		a, hasA := j.Track(base)
		b, hasB := j.Track(overlay)
		hasB = hasB && (len(selected) == 0 || selected[j.Name])
		if hasA || hasB {
			rotations := make([]quaternion.Quaternion, count)
			for i := range rotations {
				t := dst.Duration * (float64(i) / float64(count-1))
				r := rig.SampleRotation(a, t/base.Duration)
				if hasB {
					u, w := layer.At(t, overlay.Duration)
					if w != 0 {
						r = layer.Rotation(r, rig.SampleRotation(b, u/overlay.Duration), quaternion.Identity(), w)
					}
				}
				rotations[i] = r
			}
			j.Motion = append(slices.Clone(j.Motion), rig.Track{Clip: dst, Rotations: rotations})
		}
		j.Children = slices.Clone(j.Children)
		for i, c := range j.Children {
			j.Children[i] = visit(c)
		}
		return j
	}
	return visit(root), nil
}

type LayerClipNode struct {
	Skeleton              nodes.Output[rig.Joint]
	Base, Overlay, Result nodes.Output[rig.Clip]
	Layer                 nodes.Output[motion.Layer]
	Joints                nodes.Output[[]string] `description:"Exact joint names for the overlay. Empty selects all."`
	Samples               nodes.Output[int]      `default:"33"`
}

func (LayerClipNode) Description() string {
	return "Bake a named clip by overlaying selected joint rotations, retaining the original skeleton tracks."
}

func (n LayerClipNode) Out(out *nodes.StructOutput[rig.Joint]) {
	if n.Skeleton == nil || n.Base == nil || n.Overlay == nil || n.Result == nil {
		return
	}
	r, err := LayerClip(nodes.GetOutputValue(out, n.Skeleton), nodes.GetOutputValue(out, n.Base), nodes.GetOutputValue(out, n.Overlay), nodes.GetOutputValue(out, n.Result), nodes.TryGetOutputValue(out, n.Layer, motion.Layer{}), nodes.TryGetOutputValue(out, n.Joints, nil), nodes.TryGetOutputValue(out, n.Samples, 33))
	out.CaptureError(err)
	out.Set(r)
}
