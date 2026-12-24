package gltf_test

import (
	"bytes"
	"testing"

	"github.com/EliCDavis/polyform/formats/gltf"
	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/motion"
	"github.com/EliCDavis/polyform/modeling/primitives"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func skinnedLimb(t *testing.T) (*gltf.PolyformModel, rig.Joint) {
	t.Helper()
	limb, err := rig.Chain("limb", geometry.FrameTRSs(geometry.PathFrames([]vector3.Float64{
		vector3.New(0., 0., -0.9), vector3.New(0., 0., 0.), vector3.New(0., 0., 0.9),
	}, false)))
	require.NoError(t, err)
	limb, err = motion.Bend{Angle: animation.Curve(animation.UniformFrames([]float64{0, 0.5, 0}, 2)), Axis: vector3.Up[float64]()}.Apply(limb, rig.Clip{Name: "bend", Duration: 2})
	require.NoError(t, err)

	box := primitives.Cube{Width: 0.4, Height: 0.4, Depth: 2, Dimensions: 4}.Welded()
	box, err = rig.VoxelBinder{VoxelSize: 0.1, MaxInfluences: 4}.Bind(box, limb)
	require.NoError(t, err)
	return &gltf.PolyformModel{Name: "limb", Mesh: &box, Skeleton: &limb}, limb
}

func TestWrite_SkeletonBecomesASkinWithItsJointsUnderTheModel(t *testing.T) {
	model, _ := skinnedLimb(t)

	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{model}}, &buf, nil))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)

	require.Len(t, doc.Skins, 1)
	require.Len(t, doc.Skins[0].Joints, 3)
	assert.Equal(t, gltf.AccessorType_MAT4, doc.Accessors[doc.Skins[0].InverseBindMatrices].Type)
	assert.Equal(t, 3, doc.Accessors[doc.Skins[0].InverseBindMatrices].Count)

	root := doc.Skins[0].Joints[0]
	assert.Equal(t, "limb.0", doc.Nodes[root].Name)
	assert.Equal(t, []gltf.GltfId{doc.Skins[0].Joints[1]}, doc.Nodes[root].Children)

	for _, node := range doc.Nodes {
		if node.Name != "limb" {
			continue
		}
		require.NotNil(t, node.Skin)
		assert.Contains(t, node.Children, root)
		attributes := doc.Meshes[*node.Mesh].Primitives[0].Attributes
		assert.Contains(t, attributes, gltf.JOINTS_0)
		assert.Contains(t, attributes, "WEIGHTS_0")
	}
}

func TestWrite_EachClipBecomesAnAnimationOfTheJointsItMoves(t *testing.T) {
	model, _ := skinnedLimb(t)

	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{model}}, &buf, nil))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)

	require.Len(t, doc.Animations, 1)
	bend := doc.Animations[0]
	assert.Equal(t, "bend", bend.Name)
	require.Len(t, bend.Channels, 2, "the end joint is not animated")
	for i, channel := range bend.Channels {
		assert.Equal(t, gltf.AnimationChannelTargetPath_ROTATION, channel.Target.Path)
		assert.Equal(t, doc.Skins[0].Joints[i], *channel.Target.Node)
		times := doc.Accessors[bend.Samplers[channel.Sampler].Input]
		assert.Equal(t, 3, times.Count)
		assert.Equal(t, []float64{2}, times.Max)
	}
}

func TestWrite_JointTranslationAndScaleIncludeTheRestPose(t *testing.T) {
	model, limb := skinnedLimb(t)
	var err error
	limb.Children[0], err = limb.Children[0].AddTrack(rig.Track{
		Clip:         rig.Clip{Name: "bend", Duration: 2},
		Translations: animation.UniformFrames([]vector3.Float64{vector3.Zero[float64](), vector3.New(0., 0., 0.5)}, 2),
		Scales:       animation.UniformFrames([]vector3.Float64{vector3.One[float64](), vector3.Fill(2.)}, 1),
	})
	require.NoError(t, err)
	model.Skeleton = &limb

	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{model}}, &buf, nil))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)

	require.Len(t, doc.Animations, 1)
	bend := doc.Animations[0]
	largest := map[gltf.AnimationChannelTargetPath][]float64{}
	for _, channel := range bend.Channels {
		if *channel.Target.Node == doc.Skins[0].Joints[1] {
			largest[channel.Target.Path] = doc.Accessors[bend.Samplers[channel.Sampler].Output].Max
		}
	}
	require.Len(t, largest, 3)
	assert.InDelta(t, 1.4, largest[gltf.AnimationChannelTargetPath_TRANSLATION][2], 1e-6)
	assert.InDelta(t, 2, largest[gltf.AnimationChannelTargetPath_SCALE][0], 1e-6)
}

func TestWrite_MergeModelChannelsWithRig(t *testing.T) {
	model, _ := skinnedLimb(t)
	ch := gltf.PolyformAnimationChannel{
		Target: model, TargetPath: gltf.AnimationChannelTargetPath_TRANSLATION,
		Sampler: gltf.PolyformAnimationSampler{
			Interpolation: gltf.AnimationSamplerInterpolation_LINEAR,
			Times:         []float64{0, 2},
			Data:          gltf.Vector3AnimationSamplerData{vector3.Zero[float64](), vector3.Up[float64]()},
		},
	}
	scene := gltf.PolyformScene{
		Models:     []*gltf.PolyformModel{model},
		Animations: []gltf.PolyformAnimation{{Name: "bend", MergeWithRig: true, Channels: []gltf.PolyformAnimationChannel{ch}}},
	}
	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(scene, &buf, nil))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)
	require.Len(t, doc.Animations, 1)
	anim := doc.Animations[0]
	require.Len(t, anim.Channels, 3)
	require.Len(t, anim.Samplers, 3)
	assert.Equal(t, 2, anim.Channels[2].Sampler)
	assert.Equal(t, "limb", doc.Nodes[*anim.Channels[2].Target.Node].Name)
	scene.Animations[0].MergeWithRig = false
	buf.Reset()
	require.NoError(t, gltf.WriteText(scene, &buf, nil))
	doc, err = gltf.ParseGLTF(&buf)
	require.NoError(t, err)
	require.Len(t, doc.Animations, 2)
	scene.Animations[0].MergeWithRig = true
	scene.Animations[0].Name = "missing"
	require.ErrorContains(t, gltf.WriteText(scene, &buf, nil), "no rig clip")
	scene.Animations[0].Name = "bend"
	scene.Animations[0].Channels = append(scene.Animations[0].Channels, ch)
	require.ErrorContains(t, gltf.WriteText(scene, &buf, nil), "duplicate channel")
}

func TestWrite_ModelsSharingASkeletonShareItsClips(t *testing.T) {
	body, limb := skinnedLimb(t)
	sleeve := &gltf.PolyformModel{Name: "sleeve", Mesh: body.Mesh, Skeleton: &limb}

	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{body, sleeve}}, &buf, nil))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)

	require.Len(t, doc.Skins, 2)
	require.Len(t, doc.Animations, 1)
	require.Len(t, doc.Animations[0].Channels, 4)
	for i, channel := range doc.Animations[0].Channels {
		assert.Equal(t, i, channel.Sampler)
		assert.Equal(t, doc.Skins[i/2].Joints[i%2], *channel.Target.Node)
	}
}

func TestWrite_AnimatingAModelOutsideTheSceneFails(t *testing.T) {
	scene := gltf.PolyformScene{
		Models: []*gltf.PolyformModel{{Name: "inside"}},
		Animations: []gltf.PolyformAnimation{{Name: "move", Channels: []gltf.PolyformAnimationChannel{{
			Target:     &gltf.PolyformModel{Name: "outside"},
			TargetPath: gltf.AnimationChannelTargetPath_TRANSLATION,
			Sampler: gltf.PolyformAnimationSampler{
				Interpolation: gltf.AnimationSamplerInterpolation_LINEAR,
				Times:         []float64{0},
				Data:          gltf.Vector3AnimationSamplerData{vector3.Zero[float64]()},
			},
		}}}},
	}
	assert.ErrorContains(t, gltf.WriteText(scene, &bytes.Buffer{}, nil), `"outside"`)
}

func TestWrite_SkeletonWithoutSkinWeightsFails(t *testing.T) {
	model, limb := skinnedLimb(t)
	bare := primitives.Cube{Width: 0.4, Height: 0.4, Depth: 2}.Welded()
	model.Mesh = &bare
	model.Skeleton = &limb

	var buf bytes.Buffer
	err := gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{model}}, &buf, nil)
	assert.ErrorContains(t, err, "skin weights")
}
