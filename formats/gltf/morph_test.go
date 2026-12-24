package gltf

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/morph"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/require"
)

func TestSharedMeshAndIndependentMorphKeys(t *testing.T) {
	v := vector3.New[float64]
	m := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(0, 0, 0), v(1, 0, 0), v(0, 1, 0)})
	a, err := morph.Between("up", m, m.Translate(v(0, 1, 0)))
	require.NoError(t, err)
	b, err := morph.Between("out", m, m.Translate(v(0, 0, 1)))
	require.NoError(t, err)
	model := &PolyformModel{Mesh: &m, MorphTargets: []morph.Target{a, b}, MorphWeights: []float64{.6, .1}}
	x := animation.Curve(animation.UniformFrames([]float64{0, 1}, 1))
	y := animation.Curve(animation.UniformFrames([]float64{1, 0, 1}, 1))
	up, err := model.MorphChannel(a, x)
	require.NoError(t, err)
	out, err := model.MorphChannel(b, y)
	require.NoError(t, err)
	packed, err := PolyformAnimation{Channels: []PolyformAnimationChannel{out, up}}.mergeMorphChannels()
	require.NoError(t, err)
	require.Len(t, packed, 1)
	require.Equal(t, MorphWeightData{0, 1, .5, 0, 1, 1}, packed[0].Sampler.Data)
	scene := PolyformScene{Models: []*PolyformModel{{Mesh: &m}, model}, Animations: []PolyformAnimation{{Name: "two", Channels: []PolyformAnimationChannel{up, out}}}}
	w, err := NewWriterFromScene(scene)
	require.NoError(t, err)
	require.Len(t, w.meshes, 2)
	require.Empty(t, w.meshes[0].Primitives[0].Targets)
	require.Len(t, w.meshes[1].Primitives[0].Targets, 2)
	require.Equal(t, []string{"up", "out"}, w.meshes[1].Extras["targetNames"])
	require.Len(t, w.animations[0].Channels, 1)
	require.Equal(t, 6, w.accessors[w.animations[0].Samplers[0].Output].Count)
	model.MorphWeights = []float64{1}
	_, err = NewWriterFromScene(scene)
	require.Error(t, err)
}

func morphedTriangle(t *testing.T, names ...string) *PolyformModel {
	v := vector3.New[float64]
	m := modeling.NewTriangleMesh([]int{0, 1, 2}).SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{v(0, 0, 0), v(1, 0, 0), v(0, 1, 0)})
	model := &PolyformModel{Name: "face", Mesh: &m}
	for _, name := range names {
		target, err := morph.Between(name, m, m.Translate(v(0, 1, 0)))
		require.NoError(t, err)
		model.MorphTargets = append(model.MorphTargets, target)
	}
	return model
}

func TestUnanimatedMorphsHoldTheModelsWeights(t *testing.T) {
	model := morphedTriangle(t, "smile", "blink", "jaw")
	ramp := animation.Curve(animation.UniformFrames([]float64{0, 1}, 1))
	for _, test := range []struct{ weights, want []float64 }{
		{nil, []float64{0, 0, 0, 0, 1, 0}},
		{[]float64{.2, .3, .4}, []float64{.2, 0, .4, .2, 1, .4}},
	} {
		model.MorphWeights = test.weights
		ch, err := model.MorphChannel(model.MorphTargets[1], ramp)
		require.NoError(t, err)
		packed, err := PolyformAnimation{Channels: []PolyformAnimationChannel{ch}}.mergeMorphChannels()
		require.NoError(t, err)
		require.Equal(t, MorphWeightData(test.want), packed[0].Sampler.Data)
	}
}

func TestMorphChannelFollowsTheTargetThroughRenameAndReorder(t *testing.T) {
	model := morphedTriangle(t, "same", "same")
	blink := model.MorphTargets[1]
	model.MorphTargets[0], model.MorphTargets[1] = model.MorphTargets[1], model.MorphTargets[0]
	model.MorphTargets[0].Name = "renamed"
	ch, err := model.MorphChannel(blink, animation.Curve(animation.UniformFrames([]float64{0, 1}, 1)))
	require.NoError(t, err)
	require.Equal(t, 0, ch.Morph)
}

func TestMorphChannelRejectsUnknownAndRepeatedTargets(t *testing.T) {
	ramp := animation.Curve(animation.UniformFrames([]float64{0, 1}, 1))
	model := morphedTriangle(t, "smile")
	twin := morphedTriangle(t, "smile")
	_, err := model.MorphChannel(twin.MorphTargets[0], ramp)
	require.ErrorContains(t, err, `"smile" is not one of model "face"'s`)

	model.MorphTargets = append(model.MorphTargets, model.MorphTargets[0])
	_, err = model.MorphChannel(model.MorphTargets[0], ramp)
	require.ErrorContains(t, err, "more than once")
}

func TestOneClipMovesEachMorphOnce(t *testing.T) {
	ramp := animation.Curve(animation.UniformFrames([]float64{0, 1}, 1))
	model := morphedTriangle(t, "smile", "blink")
	smile, err := model.MorphChannel(model.MorphTargets[0], ramp)
	require.NoError(t, err)
	blink, err := model.MorphChannel(model.MorphTargets[1], ramp)
	require.NoError(t, err)
	clip := func(channels ...PolyformAnimationChannel) PolyformAnimation {
		return PolyformAnimation{Name: "clip", Channels: channels}
	}

	joined, err := clip(smile).Join(clip(blink))
	require.NoError(t, err)
	require.Len(t, joined.Channels, 2)
	_, err = clip(smile).Join(clip(smile))
	require.Error(t, err)

	_, err = NewWriterFromScene(PolyformScene{Models: []*PolyformModel{model}, Animations: []PolyformAnimation{clip(smile, smile)}})
	require.ErrorContains(t, err, `two channels move morph target "smile"`)
}

func TestSteppedMorphChannelsHoldBetweenKeys(t *testing.T) {
	model := morphedTriangle(t, "smile", "blink")
	step := func(i int, values ...float64) PolyformAnimationChannel {
		ch, err := model.MorphChannel(model.MorphTargets[i], animation.Curve(animation.UniformFrames(values, 1)))
		require.NoError(t, err)
		ch.Sampler.Interpolation = AnimationSamplerInterpolation_STEP
		return ch
	}
	smile, blink := step(0, 0, 1), step(1, 1, 0, 1)
	packed, err := PolyformAnimation{Channels: []PolyformAnimationChannel{smile, blink}}.mergeMorphChannels()
	require.NoError(t, err)
	require.Equal(t, MorphWeightData{0, 1, 0, 0, 1, 1}, packed[0].Sampler.Data)

	blink.Sampler.Interpolation = AnimationSamplerInterpolation_LINEAR
	_, err = PolyformAnimation{Channels: []PolyformAnimationChannel{smile, blink}}.mergeMorphChannels()
	require.ErrorContains(t, err, "mix interpolations")
}

func TestJoinUsesIdentityAndRejectsConflicts(t *testing.T) {
	a, b := &PolyformModel{Name: "repeat"}, &PolyformModel{Name: "repeat"}
	one := func(target *PolyformModel) PolyformAnimation {
		return PolyformAnimation{Channels: []PolyformAnimationChannel{{Target: target, TargetPath: AnimationChannelTargetPath_ROTATION}}}
	}
	combined, err := PolyformAnimation{Name: "two"}.Join(one(a), one(b))
	require.NoError(t, err)
	require.Len(t, combined.Channels, 2)
	_, err = PolyformAnimation{Name: "conflict"}.Join(one(a), one(a))
	require.Error(t, err)
}

func TestPivotKeepsOriginFixed(t *testing.T) {
	v := vector3.New[float64]
	point := v(1, 2, 3)
	leaf := &PolyformModel{Name: "leaf"}
	pivot := leaf.Pivot("arm", point, quaternion.FromTheta(math.Pi/2, v(0, 0, 1)), v(2, 1, 1))
	require.Same(t, leaf, pivot.Children[0].Children[0])
	transform := func(p vector3.Float64) vector3.Float64 {
		return pivot.TRS.Transform(pivot.Children[0].TRS.Transform(p))
	}
	require.InDelta(t, 0., transform(point).Distance(point), 1e-8)
	require.InDelta(t, 0., transform(v(2, 2, 3)).Distance(v(1, 4, 3)), 1e-8)
}
