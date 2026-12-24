package gltf

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"reflect"
	"slices"

	"github.com/EliCDavis/iter"
	"github.com/EliCDavis/polyform/generator/enum"
	"github.com/EliCDavis/polyform/generator/parameter"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/scalar"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/morph"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/EliCDavis/vector/vector4"
)

type WriterInstancingStrategy int

const (
	// WriterInstancingStrategy_Default effectively leaves the original scene
	// untouched. Models that utilize the EXT_mesh_gpu_instancing extension
	// will continue to do so. Models that share the same model and material
	// will remain as individual models.
	WriterInstancingStrategy_Default WriterInstancingStrategy = iota

	// WriterInstancingStrategy_Collapse looks for models that share the same
	// model and material references, and collapses them into a single model,
	// utilizing the EXT_mesh_gpu_instancing extension.
	WriterInstancingStrategy_Collapse

	// WriterInstancingStrategy_Expand takes models that utilize the
	// EXT_mesh_gpu_instancing extension, and creates a node per instance,
	// removing the need for the extension. Useful for exporting geometry
	// to viewers that don't support the extension.
	WriterInstancingStrategy_Expand
)

type PolyformScene struct {
	Models     []*PolyformModel
	Lights     []KHR_LightsPunctual
	Animations []PolyformAnimation
}

// PolyformModel is a utility structure for reading/writing to GLTF format within
// polyform, and not an actual concept found within the GLTF format.
type PolyformModel struct {
	MorphTargets []morph.Target
	MorphWeights []float64
	Name         string
	Mesh         *modeling.Mesh
	Material     *PolyformMaterial

	// TRS contains the transformation (translation, rotation, scale) for this model
	// This is optional and it will be used if the models are deduplicated and collapsed into a list of instances.
	TRS *trs.TRS

	// Utilizes the EXT_mesh_gpu_instancing extension to duplicate the model
	// without increasing the mesh data footprint on the GPU.
	// This is a list of transformations where this model should be repeated.
	// This can only used if the UseGpuInstancing flag is set on the scene.
	// If flag is not set, populating this list will cause the scene writing to fail.
	GpuInstances []trs.TRS

	// The mesh must carry Joint and Weight attributes.
	Skeleton *rig.Joint

	// Emitted from this model's node, so it follows the model's transform.
	// GpuInstances do not repeat it.
	Light *KHR_LightsPunctual

	Children []*PolyformModel
}

func (m *PolyformModel) Pivot(name string, origin vector3.Float64, rotation quaternion.Quaternion, scale vector3.Float64) *PolyformModel {
	local := trs.Position(origin.Scale(-1))
	parent := trs.New(origin, rotation, scale)
	return &PolyformModel{Name: name, TRS: &parent, Children: []*PolyformModel{{TRS: &local, Children: []*PolyformModel{m}}}}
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

func (m *PolyformModel) MorphChannel(target morph.Target, curve animation.Curve) (PolyformAnimationChannel, error) {
	index, err := m.morphIndex(target)
	if err != nil {
		return PolyformAnimationChannel{}, err
	}
	times := make([]float64, len(curve))
	weights := make(MorphWeightData, len(curve))
	for i, k := range curve {
		times[i], weights[i] = k.Time(), k.Val()
	}
	c := PolyformAnimationChannel{
		Target:     m,
		TargetPath: AnimationChannelTargetPath_WEIGHTS,
		Morph:      index,
		Sampler:    PolyformAnimationSampler{Times: times, Data: weights, Interpolation: AnimationSamplerInterpolation_LINEAR},
	}
	return c, c.validateMorph()
}

func (m *PolyformModel) packMorphChannels(channels []PolyformAnimationChannel) (PolyformAnimationChannel, error) {
	packed := channels[0]
	mix := scalar.Lerp
	if packed.Sampler.Interpolation == AnimationSamplerInterpolation_STEP {
		mix = func(a, b, t float64) float64 {
			if t < 1 {
				return a
			}
			return b
		}
	}
	curves := make([]animation.Frames[float64], len(m.MorphTargets))
	var times []float64
	for _, ch := range channels {
		name := m.MorphTargets[ch.Morph].Name
		if curves[ch.Morph] != nil {
			return packed, fmt.Errorf("two channels move morph target %q on model %q", name, m.Name)
		}
		if ch.Sampler.Interpolation != packed.Sampler.Interpolation {
			return packed, fmt.Errorf("morph channels on model %q mix interpolations", m.Name)
		}
		keys, err := animation.Keyframes(ch.Sampler.Times, []float64(ch.Sampler.Data.(MorphWeightData)))
		if err != nil {
			return packed, err
		}
		curves[ch.Morph] = keys
		times = append(times, ch.Sampler.Times...)
	}
	slices.Sort(times)
	packed.Sampler.Times = slices.Compact(times)
	if err := packed.Sampler.validateTimes(); err != nil {
		return packed, err
	}
	times = packed.Sampler.Times
	weights := make(MorphWeightData, 0, len(times)*len(curves))
	for _, t := range times {
		for i, curve := range curves {
			switch {
			case curve != nil:
				weights = append(weights, curve.At(t, mix))
			case i < len(m.MorphWeights):
				weights = append(weights, m.MorphWeights[i])
			default:
				weights = append(weights, 0)
			}
		}
	}
	packed.Sampler.Data = weights
	return packed, nil
}

func checkInstancedGroup(model *PolyformModel) error {
	if len(model.GpuInstances) == 0 || len(model.Children) == 0 {
		return nil
	}
	if model.Mesh != nil && model.Mesh.PrimitiveCount() > 0 {
		return nil
	}
	return fmt.Errorf("model %q has GPU instances but no mesh", model.Name)
}

type PolyformAnimation struct {
	MergeWithRig bool
	Name         string
	Channels     []PolyformAnimationChannel
}

// glTF allows one weights channel per node.
func (a PolyformAnimation) mergeMorphChannels() ([]PolyformAnimationChannel, error) {
	groups := make(map[*PolyformModel][]PolyformAnimationChannel)
	for _, ch := range a.Channels {
		if ch.TargetPath != AnimationChannelTargetPath_WEIGHTS {
			continue
		}
		if err := ch.validateMorph(); err != nil {
			return nil, err
		}
		groups[ch.Target] = append(groups[ch.Target], ch)
	}
	if len(groups) == 0 {
		return a.Channels, nil
	}
	merged := make([]PolyformAnimationChannel, 0, len(a.Channels))
	for _, ch := range a.Channels {
		if ch.TargetPath != AnimationChannelTargetPath_WEIGHTS {
			merged = append(merged, ch)
			continue
		}
		group, pending := groups[ch.Target]
		if !pending {
			continue
		}
		delete(groups, ch.Target)
		weights, err := ch.Target.packMorphChannels(group)
		if err != nil {
			return nil, err
		}
		merged = append(merged, weights)
	}
	return merged, nil
}

func (a PolyformAnimation) Join(clips ...PolyformAnimation) (PolyformAnimation, error) {
	out := PolyformAnimation{Name: a.Name, MergeWithRig: a.MergeWithRig}
	type key struct {
		model *PolyformModel
		path  AnimationChannelTargetPath
		morph int
	}
	seen := map[key]bool{}
	for _, c := range append([]PolyformAnimation{a}, clips...) {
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

type PolyformAnimationSampler struct {
	Interpolation AnimationSamplerInterpolation
	Times         []float64
	Data          PolyformAnimationSamplerData
}

func (s PolyformAnimationSampler) validateTimes() error {
	for i, t := range s.Times {
		if !(t >= 0 && t <= math.MaxFloat32) || i > 0 && float32(t) <= float32(s.Times[i-1]) {
			return fmt.Errorf("invalid morph time at key %d", i)
		}
	}
	return nil
}

type PolyformAnimationSamplerData interface {
	Write(w *Writer) int
}

type Vector3AnimationSamplerData []vector3.Float64

func (v Vector3AnimationSamplerData) Write(w *Writer) int {
	return w.WriteVector3(AccessorComponentType_FLOAT, iter.Array(v), 0)
}

// MorphWeightData is key-major, then target-major, as required by glTF.
type MorphWeightData []float64

func (v MorphWeightData) Write(w *Writer) int {
	return w.WriteScalar(AccessorComponentType_FLOAT, iter.Array(v), 0)
}

func (v MorphWeightData) validate() error {
	for i, weight := range v {
		if !(math.Abs(weight) <= math.MaxFloat32) {
			return fmt.Errorf("invalid morph weight %d", i)
		}
	}
	return nil
}

type RotationAnimationSamplerData []quaternion.Quaternion

func (v RotationAnimationSamplerData) Write(w *Writer) int {
	v4 := make([]vector4.Float64, len(v))
	for i, e := range v {
		v4[i] = e.Vector4()
	}
	return w.WriteVector4(AccessorComponentType_FLOAT, iter.Array(v4), 0)
}

type PolyformAnimationChannel struct {
	TargetPath AnimationChannelTargetPath
	Target     *PolyformModel
	Sampler    PolyformAnimationSampler

	// Index into the target's MorphTargets, read only for the weights path.
	Morph int
}

func (ch PolyformAnimationChannel) validateMorph() error {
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
	if err := data.validate(); err != nil {
		return err
	}
	return s.validateTimes()
}

type PolyformMaterial struct {
	Name                 string
	Extras               map[string]any
	AlphaMode            *MaterialAlphaMode
	AlphaCutoff          *float64
	PbrMetallicRoughness *PolyformPbrMetallicRoughness
	Extensions           []MaterialExtension
	NormalTexture        *PolyformNormal
	OcclusionTexture     *PolyformOcclusion
	EmissiveTexture      *PolyformTexture
	EmissiveFactor       color.Color
}

type PolyformPbrMetallicRoughness struct {
	BaseColorFactor          color.Color
	BaseColorTexture         *PolyformTexture
	MetallicFactor           *float64
	RoughnessFactor          *float64
	MetallicRoughnessTexture *PolyformTexture
}

type PolyformNormal struct {
	*PolyformTexture
	Scale *float64
}

type PolyformOcclusion struct {
	*PolyformTexture
	Strength *float64
}

type ImageCompression int

const (
	ImageCompressionFast ImageCompression = iota
	ImageCompressionBalanced
	ImageCompressionSmallest
	ImageCompressionNone
)

var _ = parameter.DefineEnum(
	enum.Value(ImageCompressionFast, "Fast", "PNG BestSpeed: quickest encode, largest file."),
	enum.Value(ImageCompressionBalanced, "Balanced", "PNG DefaultCompression."),
	enum.Value(ImageCompressionSmallest, "Smallest", "PNG BestCompression: slowest encode, smallest file."),
	enum.Value(ImageCompressionNone, "None", "Stored uncompressed."),
)

func (c ImageCompression) pngLevel() png.CompressionLevel {
	switch c {
	case ImageCompressionBalanced:
		return png.DefaultCompression
	case ImageCompressionSmallest:
		return png.BestCompression
	case ImageCompressionNone:
		return png.NoCompression
	}
	return png.BestSpeed
}

type PolyformTexture struct {
	URI        string
	Image      image.Image
	Sampler    *Sampler
	TexCoord   int
	Extensions []TextureExtension

	// How Image is encoded when written; ignored for URI textures.
	Compression ImageCompression
}

func (pt *PolyformTexture) canAddToGLTF() bool {
	if pt == nil {
		return false
	}

	return pt.URI != "" || pt.Image != nil
}

func (pm *PolyformTexture) prepareExtensions(w *Writer) (map[string]any, map[string]any) {
	var texInfoExt map[string]any
	var texExt map[string]any

	for _, ext := range pm.Extensions {
		id := ext.ExtensionID()
		if ext.IsInfo() {
			if texInfoExt == nil {
				texInfoExt = make(map[string]any)
			}

			texInfoExt[id] = ext.ToTextureExtensionData(w)
		} else {
			if texExt == nil {
				texExt = make(map[string]any)
			}

			texExt[id] = ext.ToTextureExtensionData(w)
		}

		w.extensionsUsed[id] = true
		if ext.IsRequired() {
			w.extensionsRequired[id] = true
		}
	}

	return texExt, texInfoExt
}

func (pm *PolyformMaterial) Equal(other *PolyformMaterial) bool {
	if pm == other {
		return true
	}

	if pm == nil || other == nil {
		return false
	}

	if pm.Name != other.Name {
		return false
	}
	if !pm.PbrMetallicRoughness.equal(other.PbrMetallicRoughness) {
		return false
	}
	if !pm.EmissiveTexture.equal(other.EmissiveTexture) {
		return false
	}
	if !pm.NormalTexture.equal(other.NormalTexture) {
		return false
	}
	if !pm.OcclusionTexture.equal(other.OcclusionTexture) {
		return false
	}
	if !colorsEqual(pm.EmissiveFactor, other.EmissiveFactor) {
		return false
	}

	if (pm.AlphaMode == nil) != (other.AlphaMode == nil) {
		return false
	} else if pm.AlphaMode != nil && other.AlphaMode != nil && *pm.AlphaMode != *other.AlphaMode {
		return false
	}

	if !float64PtrsEqual(pm.AlphaCutoff, other.AlphaCutoff) {
		return false
	}
	if len(pm.Extensions) != len(other.Extensions) {
		return false
	}
	for i, ext := range pm.Extensions {
		if ext != other.Extensions[i] {
			return false
		}
	}
	return true
}

func (pt *PolyformTexture) equal(other *PolyformTexture) bool {
	if pt == other {
		return true
	}

	if pt == nil || other == nil {
		return false
	}

	if pt.TexCoord != other.TexCoord {
		return false
	}

	if pt.URI != other.URI {
		return false
	}

	if !comparableEqual(pt.Image, other.Image) {
		return false
	}

	if len(pt.Extensions) != len(other.Extensions) {
		return false
	}
	for i, ext := range pt.Extensions {
		if !comparableEqual(ext, other.Extensions[i]) {
			return false
		}
	}

	if pt.Sampler == other.Sampler {
		return true
	} else if pt.Sampler == nil || other.Sampler == nil {
		return false
	}

	if pt.Sampler.MagFilter != other.Sampler.MagFilter ||
		pt.Sampler.MinFilter != other.Sampler.MinFilter ||
		pt.Sampler.WrapS != other.Sampler.WrapS ||
		pt.Sampler.WrapT != other.Sampler.WrapT {
		return false
	}

	return true
}

func (pt *PolyformNormal) equal(other *PolyformNormal) bool {
	if pt == other {
		return true
	}

	if pt == nil || other == nil {
		return false
	}

	if !pt.PolyformTexture.equal(other.PolyformTexture) {
		return false
	}
	return float64PtrsEqual(pt.Scale, other.Scale)
}

func (pt *PolyformOcclusion) equal(other *PolyformOcclusion) bool {
	if pt == other {
		return true
	}

	if pt == nil || other == nil {
		return false
	}

	if !pt.PolyformTexture.equal(other.PolyformTexture) {
		return false
	}
	return float64PtrsEqual(pt.Strength, other.Strength)
}

// == panics on an uncomparable dynamic type; those count as different.
func comparableEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == b
	}
	if !reflect.TypeOf(a).Comparable() || !reflect.TypeOf(b).Comparable() {
		return false
	}
	return a == b
}

func (pmr *PolyformPbrMetallicRoughness) equal(other *PolyformPbrMetallicRoughness) bool {
	if pmr == other {
		return true
	}

	if pmr == nil || other == nil {
		return false
	}

	if !float64PtrsEqual(pmr.MetallicFactor, other.MetallicFactor) ||
		!float64PtrsEqual(pmr.RoughnessFactor, other.RoughnessFactor) ||
		!colorsEqual(pmr.BaseColorFactor, other.BaseColorFactor) {
		return false
	}

	if !pmr.BaseColorTexture.equal(other.BaseColorTexture) ||
		!pmr.MetallicRoughnessTexture.equal(other.MetallicRoughnessTexture) {
		return false
	}

	return true
}

// Helper functions for comparing nullable values
func float64PtrsEqual(a, b *float64) bool {
	if a == b {
		return true
	} else if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func colorsEqual(a, b color.Color) bool {
	if a == b {
		return true
	} else if a == nil || b == nil {
		return false
	}
	// Since color.Color is an interface, we can only check for basic RGBA equality
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}
