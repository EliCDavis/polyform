package gltf

import (
	"fmt"
)

// JoinAnimations preserves input key times. Identity is the actual model
// reference and property, so repeated display names are safe.
func JoinAnimations(name string, clips []PolyformAnimation, mergeWithRig bool) (PolyformAnimation, error) {
	out := PolyformAnimation{Name: name, MergeWithRig: mergeWithRig}
	type key struct {
		model *PolyformModel
		path  AnimationChannelTargetPath
		morph int
	}
	seen := map[key]bool{}
	for _, c := range clips {
		for _, ch := range c.Channels {
			k := key{model: ch.Target, path: ch.TargetPath}
			if ch.TargetPath == AnimationChannelTargetPath_WEIGHTS {
				k.morph = ch.Morph
			}
			if k.model == nil {
				return PolyformAnimation{}, fmt.Errorf("clip %q has an unbound channel", c.Name)
			}
			if seen[k] {
				return PolyformAnimation{}, fmt.Errorf("clip %q repeats %s on %q, layer those tracks before joining", c.Name, k.path, k.model.Name)
			}
			seen[k] = true
			out.Channels = append(out.Channels, ch)
		}
	}
	if len(out.Channels) == 0 {
		return PolyformAnimation{}, fmt.Errorf("no channels to join")
	}
	return out, nil
}
