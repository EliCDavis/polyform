package gltf

import (
	"fmt"
	"math"

	"github.com/EliCDavis/iter"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/morph"
)

// MorphWeightData is key-major, then target-major, as required by glTF.
type MorphWeightData []float64

func (v MorphWeightData) Write(w *Writer) int {
	return w.WriteScalar(AccessorComponentType_FLOAT, iter.Array(v), 0)
}

func (w *Writer) writeMorphs(m *PolyformModel) ([]map[string]GltfId, Extra, error) {
	if len(m.MorphWeights) > 0 && len(m.MorphWeights) != len(m.MorphTargets) {
		return nil, nil, fmt.Errorf("model %q: wrong number of default morph weights", m.Name)
	}
	if len(m.MorphTargets) == 0 {
		return nil, nil, nil
	}
	var targets []map[string]GltfId
	var names []string
	for _, weight := range m.MorphWeights {
		if !finiteFloat(weight) {
			return nil, nil, fmt.Errorf("invalid default morph weight")
		}
	}
	for _, t := range m.MorphTargets {
		if err := t.Validate(*m.Mesh); err != nil {
			return nil, nil, err
		}
		attrs := map[string]GltfId{"POSITION": w.WriteVector3(AccessorComponentType_FLOAT, iter.Array(t.Positions), ARRAY_BUFFER)}
		if t.Normals != nil {
			if !m.Mesh.HasFloat3Attribute(modeling.NormalAttribute) {
				return nil, nil, fmt.Errorf("missing base normals")
			}
			attrs["NORMAL"] = w.WriteVector3(AccessorComponentType_FLOAT, iter.Array(t.Normals), ARRAY_BUFFER)
		}
		targets = append(targets, attrs)
		names = append(names, t.Name)
	}
	return targets, Extra{"targetNames": names}, nil
}

func finiteFloat(v float64) bool { return !math.IsNaN(v) && math.Abs(v) <= math.MaxFloat32 }

func validateMorphChannel(ch PolyformAnimationChannel) error {
	s := ch.Sampler
	if ch.Target == nil {
		return fmt.Errorf("missing morph animation model")
	}
	if ch.Morph < 0 || ch.Morph >= len(ch.Target.MorphTargets) {
		return fmt.Errorf("a morph channel on model %q names none of its morph targets", ch.Target.Name)
	}
	data, ok := s.Data.(MorphWeightData)
	if !ok || len(s.Times) == 0 || len(data) != len(s.Times) {
		return fmt.Errorf("expected one weight per keyframe")
	}
	if s.Interpolation != AnimationSamplerInterpolation_LINEAR && s.Interpolation != AnimationSamplerInterpolation_STEP && s.Interpolation != "" {
		return fmt.Errorf("unsupported morph interpolation %q", s.Interpolation)
	}
	for _, v := range data {
		if !finiteFloat(v) {
			return fmt.Errorf("invalid morph weight")
		}
	}
	return validateMorphTimes(s.Times)
}

func validateMorphTimes(times []float64) error {
	for i, t := range times {
		if !finiteFloat(t) || t < 0 || i > 0 && float32(t) <= float32(times[i-1]) {
			return fmt.Errorf("invalid morph time at key %d", i)
		}
	}
	return nil
}

func (m *PolyformModel) morphIndex(target morph.Target) (int, error) {
	index := -1
	for i, t := range m.MorphTargets {
		if !t.Is(target) {
			continue
		}
		if index >= 0 {
			return -1, fmt.Errorf("model %q uses morph target %q more than once", m.Name, target.Name)
		}
		index = i
	}
	if index < 0 {
		return -1, fmt.Errorf("morph target %q is not one of model %q's", target.Name, m.Name)
	}
	return index, nil
}

func MorphChannel(model *PolyformModel, target morph.Target, curve animation.Curve) (PolyformAnimationChannel, error) {
	if model == nil {
		return PolyformAnimationChannel{}, fmt.Errorf("missing morph animation model")
	}
	index, err := model.morphIndex(target)
	if err != nil {
		return PolyformAnimationChannel{}, err
	}
	times := make([]float64, len(curve))
	weights := make(MorphWeightData, len(curve))
	for i, k := range curve {
		times[i], weights[i] = k.Time(), k.Val()
	}
	c := PolyformAnimationChannel{
		Target:     model,
		TargetPath: AnimationChannelTargetPath_WEIGHTS,
		Morph:      index,
		Sampler:    PolyformAnimationSampler{Times: times, Data: weights, Interpolation: AnimationSamplerInterpolation_LINEAR},
	}
	return c, validateMorphChannel(c)
}

func holdWeight(a, b, t float64) float64 {
	if t < 1 {
		return a
	}
	return b
}

// mergeMorphChannels packs each model's morph channels into the one weights
// channel glTF allows per node, at the position of the model's first.
func mergeMorphChannels(channels []PolyformAnimationChannel) ([]PolyformAnimationChannel, error) {
	groups := make(map[*PolyformModel][]PolyformAnimationChannel)
	for _, ch := range channels {
		if ch.TargetPath != AnimationChannelTargetPath_WEIGHTS {
			continue
		}
		if err := validateMorphChannel(ch); err != nil {
			return nil, err
		}
		groups[ch.Target] = append(groups[ch.Target], ch)
	}
	if len(groups) == 0 {
		return channels, nil
	}
	merged := make([]PolyformAnimationChannel, 0, len(channels))
	for _, ch := range channels {
		if ch.TargetPath != AnimationChannelTargetPath_WEIGHTS {
			merged = append(merged, ch)
			continue
		}
		group, pending := groups[ch.Target]
		if !pending {
			continue
		}
		delete(groups, ch.Target)
		weights, err := packMorphChannels(ch.Target, group)
		if err != nil {
			return nil, err
		}
		merged = append(merged, weights)
	}
	return merged, nil
}

func packMorphChannels(model *PolyformModel, channels []PolyformAnimationChannel) (PolyformAnimationChannel, error) {
	packed := channels[0]
	mix := animation.Linear
	if packed.Sampler.Interpolation == AnimationSamplerInterpolation_STEP {
		mix = holdWeight
	}
	curves := make([]animation.Curve, len(model.MorphTargets))
	tracks := make([][]animation.Frame[float64], len(channels))
	for i, ch := range channels {
		name := model.MorphTargets[ch.Morph].Name
		if curves[ch.Morph] != nil {
			return packed, fmt.Errorf("two channels move morph target %q on model %q", name, model.Name)
		}
		if ch.Sampler.Interpolation != packed.Sampler.Interpolation {
			return packed, fmt.Errorf("morph channels on model %q mix interpolations", model.Name)
		}
		keys, err := animation.Keyframes(ch.Sampler.Times, []float64(ch.Sampler.Data.(MorphWeightData)))
		if err != nil {
			return packed, err
		}
		curves[ch.Morph], tracks[i] = keys, keys
	}
	times, err := animation.Times(tracks...)
	if err != nil {
		return packed, err
	}
	if err := validateMorphTimes(times); err != nil {
		return packed, err
	}
	weights := make(MorphWeightData, 0, len(times)*len(curves))
	for _, t := range times {
		for i, curve := range curves {
			switch {
			case curve != nil:
				weights = append(weights, animation.Sample(curve, t, mix))
			case i < len(model.MorphWeights):
				weights = append(weights, model.MorphWeights[i])
			default:
				weights = append(weights, 0)
			}
		}
	}
	packed.Sampler.Times, packed.Sampler.Data = times, weights
	return packed, nil
}
