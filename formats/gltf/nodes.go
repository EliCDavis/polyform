package gltf

import (
	"image"
	"image/color"
	"io"

	"github.com/EliCDavis/polyform/drawing/coloring"
	"github.com/EliCDavis/polyform/generator/enum"
	"github.com/EliCDavis/polyform/generator/manifest"
	"github.com/EliCDavis/polyform/generator/parameter"
	"github.com/EliCDavis/polyform/generator/registry"
	"github.com/EliCDavis/polyform/math/norm"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/morph"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/refutil"
	"github.com/EliCDavis/vector/vector2"
	"github.com/EliCDavis/vector/vector3"
)

func init() {
	factory := &refutil.TypeFactory{}

	refutil.RegisterType[nodes.Struct[ManifestNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialAnisotropyExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialClearcoatExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialSheenExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialSpecularExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialIridescenceExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialDispersionExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialTransmissionExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[MaterialVolumeExtensionNode]](factory)
	refutil.RegisterType[nodes.Struct[ModelNode]](factory)
	refutil.RegisterType[nodes.Struct[LightNode]](factory)
	refutil.RegisterType[nodes.Struct[TextureReferenceNode]](factory)
	refutil.RegisterType[nodes.Struct[TextureNode]](factory)
	refutil.RegisterType[nodes.Struct[NormalTextureNode]](factory)
	refutil.RegisterType[nodes.Struct[OcclusionTextureNode]](factory)
	refutil.RegisterType[nodes.Struct[SamplerNode]](factory)

	refutil.RegisterType[nodes.Struct[AnimationNode]](factory)
	refutil.RegisterType[nodes.Struct[TranslationAnimationChannelNode]](factory)
	refutil.RegisterType[nodes.Struct[RotationAnimationChannelNode]](factory)
	refutil.RegisterType[nodes.Struct[ScaleAnimationChannelNode]](factory)

	refutil.RegisterType[SamplerWrapNode](factory)
	refutil.RegisterType[nodes.Struct[SamplerMinFilterNode]](factory)
	refutil.RegisterType[nodes.Struct[SamplerMagFilterNode]](factory)

	refutil.RegisterType[nodes.Struct[MorphAnimationChannelNode]](factory)
	refutil.RegisterType[nodes.Struct[PivotNode]](factory)
	refutil.RegisterType[nodes.Struct[JoinAnimationsNode]](factory)
	registry.Register(factory)
}

type Artifact struct {
	Scene   PolyformScene
	Options WriterOptions
}

func (Artifact) Mime() string {
	return "model/gltf-binary"
}

func (ga Artifact) Write(w io.Writer) error {
	return WriteBinary(ga.Scene, w, nil)
}

type ManifestNode struct {
	Models     []nodes.Output[*PolyformModel]
	Animations []nodes.Output[PolyformAnimation]
}

func (gad ManifestNode) Out(out *nodes.StructOutput[manifest.Manifest]) {
	models := make([]*PolyformModel, 0, len(gad.Models))
	for _, model := range nodes.GetOutputValues(out, gad.Models) {
		if model != nil {
			models = append(models, model)
		}
	}

	entry := manifest.Entry{
		Artifact: &Artifact{
			Scene: PolyformScene{
				Models:     models,
				Animations: nodes.GetOutputValues(out, gad.Animations),
			},
			Options: WriterOptions{
				GpuInstancingStrategy: WriterInstancingStrategy_Default,
			},
		},
	}

	out.Set(manifest.SingleEntryManifest("model.glb", entry))
}

type ModelNode struct {
	Name     nodes.LiftedPort[string] `default:"Mesh"`
	Mesh     nodes.LiftedPort[modeling.Mesh]
	Material nodes.Output[PolyformMaterial]
	Children []nodes.Output[*PolyformModel]

	Translation nodes.LiftedPort[vector3.Float64]
	Rotation    nodes.LiftedPort[quaternion.Quaternion]
	Scale       nodes.LiftedPort[vector3.Float64] `default:"1,1,1"`

	GpuInstances nodes.Output[[]trs.TRS]

	Light nodes.Output[KHR_LightsPunctual]

	MorphTargets []nodes.Output[morph.Target] `description:"Relative shapes on the mesh's vertex layout, in weight order."`
	MorphWeights nodes.Output[[]float64]      `description:"Initial weight per morph target. Unset starts all shapes at zero."`

	Skeleton nodes.Output[rig.Joint] `description:"Skins the mesh; each clip on it is written as an animation."`
}

func (gmnd ModelNode) Description() string {
	return "A mesh placed in the scene with a material and a transform. Gpu Instances draws one copy of the mesh per transform, each relative to this model's own; children and the light are not repeated."
}

func (gmnd ModelNode) Out(out *nodes.Lifted[*PolyformModel]) {
	children := make([]*PolyformModel, 0, len(gmnd.Children))
	for _, child := range nodes.GetOutputValues(out, gmnd.Children) {
		if child != nil {
			children = append(children, child)
		}
	}
	instances := nodes.TryGetOutputValue(out, gmnd.GpuInstances, nil)
	// A wired list is never nil: nil is the writer's "unwired, draw once".
	if gmnd.GpuInstances != nil && instances == nil {
		instances = []trs.TRS{}
	}
	material := nodes.TryGetOutputReference(out, gmnd.Material, nil)
	light := nodes.TryGetOutputReference(out, gmnd.Light, nil)
	targets := nodes.GetOutputValues(out, gmnd.MorphTargets)
	weights := nodes.TryGetOutputValue(out, gmnd.MorphWeights, nil)
	skeleton := nodes.TryGetOutputReference(out, gmnd.Skeleton, nil)

	nodes.Zip5(
		out,
		gmnd.Name,
		gmnd.Mesh,
		gmnd.Translation,
		gmnd.Rotation,
		gmnd.Scale,
		func(name string, mesh modeling.Mesh, translation vector3.Float64, rotation quaternion.Quaternion, scale vector3.Float64) *PolyformModel {
			transform := trs.New(translation, rotation, scale)
			model := &PolyformModel{
				MorphTargets: targets, MorphWeights: weights,
				Name:         name,
				GpuInstances: instances,
				Material:     material,
				TRS:          &transform,
				Children:     children,
				Light:        light,
				Skeleton:     skeleton,
			}
			if gmnd.Mesh != nil {
				model.Mesh = &mesh
			}
			out.CaptureError(checkInstancedGroup(model))
			return model
		},
	)
}

func textureTransform(recorder nodes.ExecutionRecorder, offset nodes.Output[vector2.Float64], rotation nodes.Output[float64], scale nodes.Output[vector2.Float64]) []TextureExtension {
	o := nodes.GetOutputValue(recorder, offset)
	r := nodes.GetOutputValue(recorder, rotation)
	s := nodes.GetOutputValue(recorder, scale)
	transform := PolyformTextureTransform{}
	if o != vector2.Zero[float64]() {
		transform.Offset = &o
	}
	if r != 0 {
		transform.Rotation = &r
	}
	if s != vector2.One[float64]() {
		transform.Scale = &s
	}
	if transform.Offset == nil && transform.Rotation == nil && transform.Scale == nil {
		return nil
	}
	return []TextureExtension{transform}
}

func unormValue(recorder nodes.ExecutionRecorder, output nodes.Output[norm.UFloat64]) float64 {
	return nodes.GetOutputValue(recorder, output).Value()
}

func unormReference(recorder nodes.ExecutionRecorder, output nodes.Output[norm.UFloat64]) *float64 {
	v := unormValue(recorder, output)
	return &v
}

type TextureReferenceNode struct {
	URI      nodes.Output[string]
	Sampler  nodes.Output[Sampler]
	Offset   nodes.Output[vector2.Float64] `description:"Shifts the texture, in texture repeats. Written as KHR_texture_transform."`
	Rotation nodes.Output[float64]         `description:"Turns the texture counter-clockwise, in radians. Written as KHR_texture_transform."`
	Scale    nodes.Output[vector2.Float64] `description:"Repeats the texture this many times along u and v. Written as KHR_texture_transform." default:"1,1"`
}

func (tnd TextureReferenceNode) Out(out *nodes.StructOutput[PolyformTexture]) {
	out.Set(PolyformTexture{
		Sampler:    nodes.TryGetOutputReference(out, tnd.Sampler, nil),
		URI:        nodes.GetOutputValue(out, tnd.URI),
		Extensions: textureTransform(out, tnd.Offset, tnd.Rotation, tnd.Scale),
	})
}

func (gmnd TextureReferenceNode) Description() string {
	return "An object that combines an image and its sampler"
}

type TextureNode struct {
	Image       nodes.Output[image.Image]
	Sampler     nodes.Output[Sampler]
	Offset      nodes.Output[vector2.Float64]  `description:"Shifts the texture, in texture repeats. Written as KHR_texture_transform." advanced:"true"`
	Rotation    nodes.Output[float64]          `description:"Turns the texture counter-clockwise, in radians. Written as KHR_texture_transform." advanced:"true"`
	Scale       nodes.Output[vector2.Float64]  `description:"Repeats the texture this many times along u and v. Written as KHR_texture_transform." advanced:"true" default:"1,1"`
	Compression nodes.Output[ImageCompression] `description:"How the image is encoded when the file is written." advanced:"true" default:"Fast"`
}

func (tnd TextureNode) Out(out *nodes.StructOutput[PolyformTexture]) {
	out.Set(PolyformTexture{
		Sampler:     nodes.TryGetOutputReference(out, tnd.Sampler, nil),
		Image:       nodes.TryGetOutputValue(out, tnd.Image, nil),
		Extensions:  textureTransform(out, tnd.Offset, tnd.Rotation, tnd.Scale),
		Compression: nodes.GetOutputValue(out, tnd.Compression),
	})
}

func (gmnd TextureNode) Description() string {
	return "An object that combines an image and its sampler"
}

type NormalTextureNode struct {
	Texture nodes.Output[PolyformTexture]
	Scale   nodes.Output[float64] `default:"1"`
}

func (tnd NormalTextureNode) Description() string {
	return "A normal map plus how strongly it applies."
}

func (tnd NormalTextureNode) Out(out *nodes.StructOutput[PolyformNormal]) {
	out.Set(PolyformNormal{
		Scale:           nodes.GetOutputReference(out, tnd.Scale),
		PolyformTexture: nodes.TryGetOutputReference(out, tnd.Texture, nil),
	})
}

type OcclusionTextureNode struct {
	Texture  nodes.Output[PolyformTexture] `description:"Ambient occlusion, read from the red channel: 0 fully occluded, 1 open."`
	Strength nodes.Output[norm.UFloat64]   `description:"How much of the occlusion applies, 0 to 1." default:"1"`
}

func (tnd OcclusionTextureNode) Description() string {
	return "An ambient occlusion map plus how strongly it applies."
}

func (tnd OcclusionTextureNode) Out(out *nodes.StructOutput[PolyformOcclusion]) {
	out.Set(PolyformOcclusion{
		Strength:        unormReference(out, tnd.Strength),
		PolyformTexture: nodes.TryGetOutputReference(out, tnd.Texture, nil),
	})
}

type SamplerNode struct {
	MagFilter nodes.Output[SamplerMagFilter] `description:"Magnification filter"`
	MinFilter nodes.Output[SamplerMinFilter] `description:"Minification filter"`
	WrapS     nodes.Output[SamplerWrap]      `description:"S (U) wrapping mode"`
	WrapT     nodes.Output[SamplerWrap]      `description:"T (V) wrapping mode"`
}

func (tnd SamplerNode) Out(out *nodes.StructOutput[Sampler]) {
	out.Set(Sampler{
		MagFilter: nodes.TryGetOutputValue(out, tnd.MagFilter, SamplerMagFilter_NEAREST),
		MinFilter: nodes.TryGetOutputValue(out, tnd.MinFilter, SamplerMinFilter_NEAREST),
		WrapS:     nodes.TryGetOutputValue(out, tnd.WrapS, SamplerWrap_REPEAT),
		WrapT:     nodes.TryGetOutputValue(out, tnd.WrapT, SamplerWrap_REPEAT),
	})
}

func (SamplerNode) Description() string {
	return "Texture sampler properties for filtering and wrapping modes"
}

type SamplerWrapNode struct {
}

func (SamplerWrapNode) Name() string {
	return "Sampler Wrap"
}

func (SamplerWrapNode) Inputs() map[string]nodes.InputPort {
	return nil
}

func (p *SamplerWrapNode) Outputs() map[string]nodes.OutputPort {
	return map[string]nodes.OutputPort{
		"Clamp To Edge": nodes.ConstOutput[SamplerWrap]{
			Ref:             p,
			Val:             SamplerWrap_CLAMP_TO_EDGE,
			PortName:        "Clamp To Edge",
			PortDescription: "The last pixel of the texture stretches to the edge of the mesh.",
		},

		"Mirrored Repeat": nodes.ConstOutput[SamplerWrap]{
			Ref:             p,
			Val:             SamplerWrap_MIRRORED_REPEAT,
			PortName:        "Mirrored Repeat",
			PortDescription: "The texture will repeats to infinity, mirroring on each repeat",
		},

		"Repeat": nodes.ConstOutput[SamplerWrap]{
			Ref:             p,
			Val:             SamplerWrap_REPEAT,
			PortName:        "Repeat",
			PortDescription: "The texture will simply repeat to infinity.",
		},
	}
}

type SamplerMagFilterNode struct {
}

func (SamplerMagFilterNode) Name() string {
	return "Sampler Mag Filter"
}

func (SamplerMagFilterNode) Description() string {
	return "These define the texture magnification function to be used when the pixel being textured maps to an area less than or equal to one texture element (texel)"
}

func (SamplerMagFilterNode) Inputs() map[string]nodes.InputPort {
	return nil
}

func (p *SamplerMagFilterNode) Outputs() map[string]nodes.OutputPort {
	return map[string]nodes.OutputPort{
		"Nearest": nodes.ConstOutput[SamplerMagFilter]{
			Ref:             p,
			Val:             SamplerMagFilter_NEAREST,
			PortName:        "Nearest",
			PortDescription: "The value of the texture element that is nearest (in Manhattan distance) to the specified texture coordinates",
		},

		"Linear": nodes.ConstOutput[SamplerMagFilter]{
			Ref:             p,
			Val:             SamplerMagFilter_LINEAR,
			PortName:        "Linear",
			PortDescription: "The weighted average of the four texture elements that are closest to the specified texture coordinates, and can include items wrapped or repeated from other parts of a texture, depending on the values of wrapS and wrapT, and on the exact mapping.",
		},
	}
}

// Descriptions pulled from Three.js
// http://threejs.org/docs/#api/en/constants/Textures

type SamplerMinFilterNode struct {
}

func (SamplerMinFilterNode) Name() string {
	return "Sampler Min Filter"
}

func (SamplerMinFilterNode) Description() string {
	return "These define the texture minifying function that is used whenever the pixel being textured maps to an area greater than one texture element (texel)."
}

func (SamplerMinFilterNode) Inputs() map[string]nodes.InputPort {
	return nil
}

func (p *SamplerMinFilterNode) Outputs() map[string]nodes.OutputPort {
	return map[string]nodes.OutputPort{
		"Nearest": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_NEAREST,
			PortName:        "Nearest",
			PortDescription: "The value of the texture element that is nearest (in Manhattan distance) to the specified texture coordinates",
		},

		"Linear": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_LINEAR,
			PortName:        "Linear",
			PortDescription: "The weighted average of the four texture elements that are closest to the specified texture coordinates, and can include items wrapped or repeated from other parts of a texture, depending on the values of wrapS and wrapT, and on the exact mapping.",
		},

		"Nearest Mipmap Nearest": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_NEAREST_MIPMAP_NEAREST,
			PortName:        "Nearest Mipmap Nearest",
			PortDescription: "Chooses the mipmap that most closely matches the size of the pixel being textured and uses the NearestFilter criterion (the texel nearest to the center of the pixel) to produce a texture value.",
		},

		"Linear Mipmap Nearest": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_LINEAR_MIPMAP_NEAREST,
			PortName:        "Linear Mipmap Nearest",
			PortDescription: "Chooses the mipmap that most closely matches the size of the pixel being textured and uses the LinearFilter criterion (a weighted average of the four texels that are closest to the center of the pixel) to produce a texture value.",
		},

		"Nearest Mipmap Linear": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_NEAREST_MIPMAP_LINEAR,
			PortName:        "Nearest Mipmap Linear",
			PortDescription: "Chooses the two mipmaps that most closely match the size of the pixel being textured and uses the NearestFilter criterion to produce a texture value from each mipmap. The final texture value is a weighted average of those two values.",
		},

		"Linear Mipmap Linear": nodes.ConstOutput[SamplerMinFilter]{
			Ref:             p,
			Val:             SamplerMinFilter_LINEAR_MIPMAP_LINEAR,
			PortName:        "Linear Mipmap Linear",
			PortDescription: "Chooses the two mipmaps that most closely match the size of the pixel being textured and uses the LinearFilter criterion to produce a texture value from each mipmap. The final texture value is a weighted average of those two values.",
		},
	}
}

type AlphaMode int

const (
	AlphaOpaque AlphaMode = iota
	AlphaMask
	AlphaBlend
)

var _ = parameter.DefineEnum(
	enum.Value(AlphaOpaque, "OPAQUE", "Alpha is ignored; the surface is fully opaque."),
	enum.Value(AlphaMask, "MASK", "Fully opaque or fully transparent, cut at Alpha Cutoff."),
	enum.Value(AlphaBlend, "BLEND", "Composited over the background by alpha."),
)

func (m AlphaMode) toGLTF() MaterialAlphaMode {
	switch m {
	case AlphaMask:
		return MaterialAlphaMode_MASK
	case AlphaBlend:
		return MaterialAlphaMode_BLEND
	}
	return MaterialAlphaMode_OPAQUE
}

// https://registry.khronos.org/glTF/specs/2.0/glTF-2.0.html#reference-material

type MaterialNode struct {
	Name nodes.Output[string] `description:"Name of the material" advanced:"true"`

	Color                    nodes.Output[coloring.Color]    `description:"Base color as picked on screen (sRGB). Converted to linear on export, and multiplies the color texture." default:"#ffffff"`
	ColorTexture             nodes.Output[PolyformTexture]   `description:"The base color texture. The first three components (RGB) MUST be encoded with the sRGB transfer function. They specify the base color of the material. If the fourth component (A) is present, it represents the linear alpha coverage of the material. Otherwise, the alpha coverage is equal to 1.0. The material.alphaMode property specifies how alpha is interpreted. The stored texels MUST NOT be premultiplied. When undefined, the texture MUST be sampled as having 1.0 in all components."`
	MetallicFactor           nodes.Output[norm.UFloat64]     `description:"The factor for the metalness of the material. This value defines a linear multiplier for the sampled metalness values of the metallic-roughness texture." default:"1"`
	RoughnessFactor          nodes.Output[norm.UFloat64]     `description:"The factor for the roughness of the material. This value defines a linear multiplier for the sampled roughness values of the metallic-roughness texture." default:"1"`
	MetallicRoughnessTexture nodes.Output[PolyformTexture]   `description:"The metallic-roughness texture. The metalness values are sampled from the B channel. The roughness values are sampled from the G channel. These values MUST be encoded with a linear transfer function. If other channels are present (R or A), they MUST be ignored for metallic-roughness calculations. When undefined, the texture MUST be sampled as having 1.0 in G and B components."`
	EmissiveTexture          nodes.Output[PolyformTexture]   `description:"The emissive texture. It controls the color and intensity of the light being emitted by the material. This texture contains RGB components encoded with the sRGB transfer function. If a fourth component (A) is present, it MUST be ignored. When undefined, the texture MUST be sampled as having 1.0 in RGB components." advanced:"true"`
	EmissiveFactor           nodes.Output[coloring.Color]    `description:"Emitted color as picked on screen (sRGB). Converted to linear on export, and multiplies the emissive texture." default:"#000000" advanced:"true"`
	NormalTexture            nodes.Output[PolyformNormal]    `description:"The tangent space normal texture. The texture encodes RGB components with linear transfer function. Each texel represents the XYZ components of a normal vector in tangent space. The normal vectors use the convention +X is right and +Y is up. +Z points toward the viewer. If a fourth component (A) is present, it **MUST** be ignored. When undefined, the material does not have a tangent space normal texture."`
	OcclusionTexture         nodes.Output[PolyformOcclusion] `description:"Ambient occlusion map, darkening crevices under ambient light." advanced:"true"`
	AlphaMode                nodes.Output[AlphaMode]         `description:"How the material's alpha, from Color and Color Texture, is interpreted." advanced:"true" default:"OPAQUE"`
	AlphaCutoff              nodes.Output[float64]           `description:"With alpha mode MASK: alpha below this is cut away." advanced:"true" default:"0.5"`
	Unlit                    nodes.Output[bool]              `description:"Shows Color as is, ignoring lighting. Written as KHR_materials_unlit." advanced:"true"`

	// Extensions
	IndexOfRefraction nodes.Output[float64]              `description:"Written as KHR_materials_ior when it differs from 1.5." advanced:"true" default:"1.5"`
	Transmission      nodes.Output[PolyformTransmission] `advanced:"true"`
	Volume            nodes.Output[PolyformVolume]       `advanced:"true"`
	Anisotropy        nodes.Output[PolyformAnisotropy]   `advanced:"true"`
	Clearcoat         nodes.Output[PolyformClearcoat]    `advanced:"true"`
	Sheen             nodes.Output[PolyformSheen]        `advanced:"true"`
	Specular          nodes.Output[PolyformSpecular]     `advanced:"true"`
	Iridescence       nodes.Output[PolyformIridescence]  `advanced:"true"`
	Dispersion        nodes.Output[PolyformDispersion]   `advanced:"true"`
	EmissiveStrength  nodes.Output[float64]              `description:"Multiplier on the emissive color, written as KHR_materials_emissive_strength when it differs from 1." advanced:"true" default:"1"`
}

func (gmnd MaterialNode) Out(out *nodes.StructOutput[PolyformMaterial]) {
	pbr := &PolyformPbrMetallicRoughness{
		BaseColorFactor: nodes.GetOutputValue(out, gmnd.Color).SRGBToLinear(),
		MetallicFactor:  unormReference(out, gmnd.MetallicFactor),
		RoughnessFactor: unormReference(out, gmnd.RoughnessFactor),
	}

	if gmnd.ColorTexture != nil {
		tex := nodes.GetOutputReference(out, gmnd.ColorTexture)
		if tex.canAddToGLTF() {
			pbr.BaseColorTexture = tex
		}
	}

	var emissiveTexture *PolyformTexture
	if gmnd.EmissiveTexture != nil {
		tex := nodes.GetOutputReference(out, gmnd.EmissiveTexture)
		if tex.canAddToGLTF() {
			emissiveTexture = tex
		}
	}

	if gmnd.MetallicRoughnessTexture != nil {
		tex := nodes.GetOutputReference(out, gmnd.MetallicRoughnessTexture)
		if tex.canAddToGLTF() {
			pbr.MetallicRoughnessTexture = tex
		}
	}

	var emissiveFactor color.Color = nodes.GetOutputValue(out, gmnd.EmissiveFactor).SRGBToLinear()

	extensions := make([]MaterialExtension, 0)
	if gmnd.Transmission != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Transmission))
	}

	if gmnd.Volume != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Volume))
	}

	if ior := nodes.GetOutputValue(out, gmnd.IndexOfRefraction); ior != 1.5 {
		extensions = append(extensions, PolyformIndexOfRefraction{IOR: &ior})
	}

	if gmnd.Anisotropy != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Anisotropy))
	}

	if gmnd.Clearcoat != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Clearcoat))
	}

	if gmnd.Sheen != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Sheen))
	}

	if gmnd.Specular != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Specular))
	}

	if gmnd.Iridescence != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Iridescence))
	}

	if gmnd.Dispersion != nil {
		extensions = append(extensions, nodes.GetOutputValue(out, gmnd.Dispersion))
	}

	if strength := nodes.GetOutputValue(out, gmnd.EmissiveStrength); strength != 1 {
		extensions = append(extensions, PolyformEmissiveStrength{EmissiveStrength: &strength})
	}

	if nodes.GetOutputValue(out, gmnd.Unlit) {
		extensions = append(extensions, PolyformUnlit{})
	}

	var normalTex *PolyformNormal
	if gmnd.NormalTexture != nil {
		tex := nodes.TryGetOutputReference(out, gmnd.NormalTexture, nil)
		if tex.canAddToGLTF() {
			normalTex = tex
		}
	}

	var occlusionTex *PolyformOcclusion
	if gmnd.OcclusionTexture != nil {
		tex := nodes.TryGetOutputReference(out, gmnd.OcclusionTexture, nil)
		if tex.canAddToGLTF() {
			occlusionTex = tex
		}
	}

	var alphaMode *MaterialAlphaMode
	mode := nodes.GetOutputValue(out, gmnd.AlphaMode)
	if mode != AlphaOpaque {
		wire := mode.toGLTF()
		alphaMode = &wire
	}
	var alphaCutoff *float64
	if mode == AlphaMask {
		alphaCutoff = nodes.GetOutputReference(out, gmnd.AlphaCutoff)
	}

	out.Set(PolyformMaterial{
		Name:                 nodes.GetOutputValue(out, gmnd.Name),
		PbrMetallicRoughness: pbr,
		Extensions:           extensions,
		EmissiveFactor:       emissiveFactor,
		NormalTexture:        normalTex,
		OcclusionTexture:     occlusionTex,
		EmissiveTexture:      emissiveTexture,
		AlphaMode:            alphaMode,
		AlphaCutoff:          alphaCutoff,
	})
}

func (gmnd MaterialNode) Description() string {
	return "The material appearance of a primitive"
}

type MaterialTransmissionExtensionNode struct {
	Factor  nodes.Output[norm.UFloat64]   `description:"The base percentage of light that is transmitted through the surface"`
	Texture nodes.Output[PolyformTexture] `description:"A texture that defines the transmission percentage of the surface, stored in the R channel. This will be multiplied by transmissionFactor."`
}

func (node MaterialTransmissionExtensionNode) Out(out *nodes.StructOutput[PolyformTransmission]) {
	out.Set(PolyformTransmission{
		Factor:  unormValue(out, node.Factor),
		Texture: nodes.TryGetOutputReference(out, node.Texture, nil),
	})
}

func (node MaterialTransmissionExtensionNode) Description() string {
	return "The KHR_materials_transmission extension provides a way to define glTF 2.0 materials that are transparent to light in a physically plausible way. That is, it enables the creation of transparent materials that absorb, reflect and transmit light depending on the incident angle and the wavelength of light."
}

type MaterialVolumeExtensionNode struct {
	ThicknessFactor     nodes.Output[float64]         `description:"The thickness of the volume beneath the surface. The value is given in the coordinate space of the mesh. If the value is 0 the material is thin-walled. Otherwise the material is a volume boundary. The doubleSided property has no effect on volume boundaries. Range is [0, +inf)."`
	AttenuationDistance nodes.Output[float64]         `description:"Density of the medium given as the average distance that light travels in the medium before interacting with a particle. The value is given in world space. 0 means light is never attenuated."`
	AttenuationColor    nodes.Output[coloring.Color]  `description:"The color that white light turns into due to absorption when reaching the attenuation distance." default:"#ffffff"`
	ThicknessTexture    nodes.Output[PolyformTexture] `description:"Thickness across the surface, read from the G channel; multiplied by Thickness Factor."`
}

func (node MaterialVolumeExtensionNode) Out(out *nodes.StructOutput[PolyformVolume]) {
	out.Set(PolyformVolume{
		ThicknessFactor:     nodes.GetOutputValue(out, node.ThicknessFactor),
		ThicknessTexture:    nodes.TryGetOutputReference(out, node.ThicknessTexture, nil),
		AttenuationColor:    nodes.GetOutputValue(out, node.AttenuationColor),
		AttenuationDistance: positiveOrNil(nodes.GetOutputValue(out, node.AttenuationDistance)),
	})
}

func positiveOrNil(v float64) *float64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func (node MaterialVolumeExtensionNode) Description() string {
	return "By default, a glTF 2.0 material describes the scattering properties of a surface enclosing an infinitely thin volume. The surface defined by the mesh represents a thin wall. The volume extension makes it possible to turn the surface into an interface between volumes. The mesh to which the material is attached defines the boundaries of an homogeneous medium and therefore must be manifold. Volumes provide effects like refraction, absorption and scattering. Scattering is not subject of this extension."
}

type MaterialAnisotropyExtensionNode struct {
	AnisotropyStrength nodes.Output[norm.UFloat64]   `description:"The anisotropy strength. When the anisotropy texture is present, this value is multiplied by the texture's blue channel."`
	AnisotropyRotation nodes.Output[float64]         `description:"The rotation of the anisotropy in tangent, bitangent space, measured in radians counter-clockwise from the tangent. When the anisotropy texture is present, this value provides additional rotation to the vectors in the texture."`
	AnisotropyTexture  nodes.Output[PolyformTexture] `description:"Per-texel direction in red and green (tangent and bitangent, -1 to 1 stored as 0 to 1) and strength in blue, linear."`
}

func (node MaterialAnisotropyExtensionNode) Out(out *nodes.StructOutput[PolyformAnisotropy]) {
	out.Set(PolyformAnisotropy{
		AnisotropyStrength: unormValue(out, node.AnisotropyStrength),
		AnisotropyRotation: nodes.GetOutputValue(out, node.AnisotropyRotation),
		AnisotropyTexture:  nodes.TryGetOutputReference(out, node.AnisotropyTexture, nil),
	})
}

func (node MaterialAnisotropyExtensionNode) Description() string {
	return "This extension defines the anisotropic property of a material. An asymmetric specular lobe model is introduced to allow for such phenomena. The visually distinct feature of that lobe is the elongated appearance of the specular reflection."
}

type MaterialClearcoatExtensionNode struct {
	ClearcoatFactor           nodes.Output[norm.UFloat64]
	ClearcoatRoughnessFactor  nodes.Output[norm.UFloat64]
	ClearcoatTexture          nodes.Output[PolyformTexture] `description:"Coat strength across the surface, read from the R channel; multiplied by Clearcoat Factor."`
	ClearcoatRoughnessTexture nodes.Output[PolyformTexture] `description:"Coat roughness across the surface, read from the G channel; multiplied by Clearcoat Roughness Factor."`
	ClearcoatNormalTexture    nodes.Output[PolyformNormal]  `description:"Normal map for the coat alone; the base keeps its own Normal Texture."`
}

func (node MaterialClearcoatExtensionNode) Out(out *nodes.StructOutput[PolyformClearcoat]) {
	out.Set(PolyformClearcoat{
		ClearcoatFactor:           unormValue(out, node.ClearcoatFactor),
		ClearcoatRoughnessFactor:  unormValue(out, node.ClearcoatRoughnessFactor),
		ClearcoatTexture:          nodes.TryGetOutputReference(out, node.ClearcoatTexture, nil),
		ClearcoatRoughnessTexture: nodes.TryGetOutputReference(out, node.ClearcoatRoughnessTexture, nil),
		ClearcoatNormalTexture:    nodes.TryGetOutputReference(out, node.ClearcoatNormalTexture, nil),
	})
}

func (node MaterialClearcoatExtensionNode) Description() string {
	return "A clear coat is a common technique used in Physically-Based Rendering to represent a protective layer applied to a base material."
}

type MaterialSheenExtensionNode struct {
	ColorFactor      nodes.Output[coloring.Color]  `description:"Color of the sheen layer, in linear space. Black is no sheen." default:"#000000"`
	ColorTexture     nodes.Output[PolyformTexture] `description:"Sheen color texture, RGB in sRGB; multiplied by the color factor."`
	RoughnessFactor  nodes.Output[norm.UFloat64]   `description:"Roughness of the sheen layer, 0 to 1."`
	RoughnessTexture nodes.Output[PolyformTexture] `description:"Sheen roughness texture, read from the alpha channel, linear; multiplied by the roughness factor."`
}

func (node MaterialSheenExtensionNode) Out(out *nodes.StructOutput[PolyformSheen]) {
	out.Set(PolyformSheen{
		SheenColorFactor:      nodes.GetOutputValue(out, node.ColorFactor),
		SheenColorTexture:     nodes.TryGetOutputReference(out, node.ColorTexture, nil),
		SheenRoughnessFactor:  unormValue(out, node.RoughnessFactor),
		SheenRoughnessTexture: nodes.TryGetOutputReference(out, node.RoughnessTexture, nil),
	})
}

func (node MaterialSheenExtensionNode) Description() string {
	return "KHR_materials_sheen: a soft specular layer over the base material that brightens toward grazing angles. Set it on MaterialNode's Sheen port."
}

func (node MaterialSheenExtensionNode) Keywords() []string {
	return []string{"fuzz"}
}

type MaterialSpecularExtensionNode struct {
	Factor       nodes.Output[norm.UFloat64]   `description:"Strength of the specular reflection, 0 to 1." default:"1"`
	Texture      nodes.Output[PolyformTexture] `description:"Specular strength texture, read from the alpha channel; multiplied by Factor."`
	ColorFactor  nodes.Output[coloring.Color]  `description:"F0 color of the specular reflection, linear RGB." default:"#ffffff"`
	ColorTexture nodes.Output[PolyformTexture] `description:"Specular color texture, RGB in sRGB; multiplied by the color factor."`
}

func (node MaterialSpecularExtensionNode) Out(out *nodes.StructOutput[PolyformSpecular]) {
	out.Set(PolyformSpecular{
		Factor:       unormReference(out, node.Factor),
		Texture:      nodes.TryGetOutputReference(out, node.Texture, nil),
		ColorFactor:  nodes.GetOutputValue(out, node.ColorFactor),
		ColorTexture: nodes.TryGetOutputReference(out, node.ColorTexture, nil),
	})
}

func (node MaterialSpecularExtensionNode) Description() string {
	return "KHR_materials_specular: the strength and F0 color of a dielectric's specular reflection, for tinted or dulled highlights that metallic/roughness alone cannot express. Set it on MaterialNode's Specular port."
}

func (node MaterialSpecularExtensionNode) Keywords() []string {
	return []string{"f0", "reflectance"}
}

type MaterialIridescenceExtensionNode struct {
	Factor            nodes.Output[norm.UFloat64]   `description:"Iridescence intensity, 0 to 1."`
	Texture           nodes.Output[PolyformTexture] `description:"Iridescence intensity texture, read from the R channel, linear; multiplied by Factor."`
	IndexOfRefraction nodes.Output[float64]         `description:"Index of refraction of the thin film." default:"1.3"`
	ThicknessMinimum  nodes.Output[float64]         `description:"Minimum thin-film thickness in nanometers." default:"100"`
	ThicknessMaximum  nodes.Output[float64]         `description:"Maximum thin-film thickness in nanometers." default:"400"`
	ThicknessTexture  nodes.Output[PolyformTexture] `description:"Thin-film thickness texture, read from the G channel, interpolating between the minimum and maximum thickness."`
}

func (node MaterialIridescenceExtensionNode) Out(out *nodes.StructOutput[PolyformIridescence]) {
	out.Set(PolyformIridescence{
		IridescenceFactor:           unormValue(out, node.Factor),
		IridescenceTexture:          nodes.TryGetOutputReference(out, node.Texture, nil),
		IridescenceIor:              nodes.GetOutputReference(out, node.IndexOfRefraction),
		IridescenceThicknessMinimum: nodes.GetOutputReference(out, node.ThicknessMinimum),
		IridescenceThicknessMaximum: nodes.GetOutputReference(out, node.ThicknessMaximum),
		IridescenceThicknessTexture: nodes.TryGetOutputReference(out, node.ThicknessTexture, nil),
	})
}

func (node MaterialIridescenceExtensionNode) Description() string {
	return "KHR_materials_iridescence: thin-film interference colors that shift with viewing angle. Set it on MaterialNode's Iridescence port."
}

func (node MaterialIridescenceExtensionNode) Keywords() []string {
	return []string{"rainbow"}
}

type MaterialDispersionExtensionNode struct {
	Dispersion nodes.Output[float64] `description:"Dispersion as 20 / Abbe number: about 0.33 at Abbe 60, 0.5 at Abbe 40, 0 for none."`
}

func (node MaterialDispersionExtensionNode) Out(out *nodes.StructOutput[PolyformDispersion]) {
	out.Set(PolyformDispersion{
		Dispersion: nodes.GetOutputValue(out, node.Dispersion),
	})
}

func (node MaterialDispersionExtensionNode) Description() string {
	return "KHR_materials_dispersion: the spread of the index of refraction across wavelengths, which splits refracted light into colors. Needs a transmissive material with an IOR to show. Set it on MaterialNode's Dispersion port."
}

func (node MaterialDispersionExtensionNode) Keywords() []string {
	return []string{"abbe", "prism"}
}

type AnimationNode struct {
	MergeWithRig nodes.Output[bool] `description:"Append these model channels to the unique rig clip of the same name in this scene."`
	Name         nodes.Output[string]
	Channels     []nodes.Output[PolyformAnimationChannel]
}

func (node AnimationNode) Description() string {
	return "An animation built from a set of channels."
}

func (node AnimationNode) Out(out *nodes.StructOutput[PolyformAnimation]) {
	out.Set(PolyformAnimation{
		MergeWithRig: nodes.TryGetOutputValue(out, node.MergeWithRig, false),
		Name:         nodes.GetOutputValue(out, node.Name),
		Channels:     nodes.GetOutputValues(out, node.Channels),
	})
}

func validateChannelNode[T any](
	out nodes.ExecutionRecorder,
	Target nodes.Output[*PolyformModel],
	Frames nodes.Output[[]animation.Frame[T]],
) (*PolyformModel, []animation.Frame[T], error) {
	target := nodes.TryGetOutputValue(out, Target, nil)
	if target == nil {
		return nil, nil, nodes.NilInputError{Input: Target}
	}

	frames := nodes.TryGetOutputValue(out, Frames, nil)
	if len(frames) == 0 {
		return nil, nil, nodes.InvalidInputError{
			Input:   Frames,
			Message: "Can't create an animation with 0 frames",
		}
	}

	return target, frames, nil
}

type TranslationAnimationChannelNode struct {
	Target        nodes.Output[*PolyformModel]
	Interpolation nodes.Output[AnimationSamplerInterpolation]
	Frames        nodes.Output[[]animation.Frame[vector3.Float64]]
}

func (node TranslationAnimationChannelNode) Description() string {
	return "Animates a model's position over a set of keyframes."
}

func (node TranslationAnimationChannelNode) Out(out *nodes.StructOutput[PolyformAnimationChannel]) {
	target, frames, err := validateChannelNode(out, node.Target, node.Frames)
	if err != nil {
		out.CaptureError(err)
		return
	}

	times := make([]float64, len(frames))
	for i, v := range frames {
		times[i] = v.Time()
	}

	interpolation := nodes.TryGetOutputValue(out, node.Interpolation, AnimationSamplerInterpolation_LINEAR)

	var data []vector3.Float64
	switch interpolation {
	case AnimationSamplerInterpolation_LINEAR, AnimationSamplerInterpolation_STEP:
		data = make([]vector3.Float64, len(times))
		for i, v := range frames {
			data[i] = v.Val()
		}

	default:
		out.CaptureError(nodes.InvalidInputError{
			Input:   node.Interpolation,
			Message: "unimplemented interpolation",
		})
		return
	}

	out.Set(PolyformAnimationChannel{
		TargetPath: AnimationChannelTargetPath_TRANSLATION,
		Target:     target,
		Sampler: PolyformAnimationSampler{
			Interpolation: interpolation,
			Times:         times,
			Data:          Vector3AnimationSamplerData(data),
		},
	})
}

type RotationAnimationChannelNode struct {
	Target        nodes.Output[*PolyformModel]
	Interpolation nodes.Output[AnimationSamplerInterpolation]
	Frames        nodes.Output[[]animation.Frame[quaternion.Quaternion]]
}

func (node RotationAnimationChannelNode) Description() string {
	return "Animates a model's rotation over a set of keyframes."
}

func (node RotationAnimationChannelNode) Out(out *nodes.StructOutput[PolyformAnimationChannel]) {
	target, frames, err := validateChannelNode(out, node.Target, node.Frames)
	if err != nil {
		out.CaptureError(err)
		return
	}

	times := make([]float64, len(frames))
	for i, v := range frames {
		times[i] = v.Time()
	}

	interpolation := nodes.TryGetOutputValue(out, node.Interpolation, AnimationSamplerInterpolation_LINEAR)

	var data []quaternion.Quaternion
	switch interpolation {
	case AnimationSamplerInterpolation_LINEAR, AnimationSamplerInterpolation_STEP:
		data = make([]quaternion.Quaternion, len(times))
		for i, v := range frames {
			data[i] = v.Val()
		}

	default:
		out.CaptureError(nodes.InvalidInputError{
			Input:   node.Interpolation,
			Message: "unimplemented interpolation",
		})
		return
	}

	out.Set(PolyformAnimationChannel{
		TargetPath: AnimationChannelTargetPath_ROTATION,
		Target:     target,
		Sampler: PolyformAnimationSampler{
			Interpolation: interpolation,
			Times:         times,
			Data:          RotationAnimationSamplerData(data),
		},
	})
}

type ScaleAnimationChannelNode struct {
	Target        nodes.Output[*PolyformModel]
	Interpolation nodes.Output[AnimationSamplerInterpolation]
	Frames        nodes.Output[[]animation.Frame[vector3.Float64]]
}

func (node ScaleAnimationChannelNode) Description() string {
	return "Animates a model's scale over a set of keyframes."
}

func (node ScaleAnimationChannelNode) Out(out *nodes.StructOutput[PolyformAnimationChannel]) {
	target, frames, err := validateChannelNode(out, node.Target, node.Frames)
	if err != nil {
		out.CaptureError(err)
		return
	}

	times := make([]float64, len(frames))
	for i, v := range frames {
		times[i] = v.Time()
	}

	interpolation := nodes.TryGetOutputValue(out, node.Interpolation, AnimationSamplerInterpolation_LINEAR)

	var data []vector3.Float64
	switch interpolation {
	case AnimationSamplerInterpolation_LINEAR, AnimationSamplerInterpolation_STEP:
		data = make([]vector3.Float64, len(times))
		for i, v := range frames {
			data[i] = v.Val()
		}

	default:
		out.CaptureError(nodes.InvalidInputError{
			Input:   node.Interpolation,
			Message: "unimplemented interpolation",
		})
		return
	}

	out.Set(PolyformAnimationChannel{
		TargetPath: AnimationChannelTargetPath_SCALE,
		Target:     target,
		Sampler: PolyformAnimationSampler{
			Interpolation: interpolation,
			Times:         times,
			Data:          Vector3AnimationSamplerData(data),
		},
	})
}
