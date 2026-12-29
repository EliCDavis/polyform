package gltf_test

import (
	"bytes"
	"io"
	"slices"
	"testing"

	"github.com/EliCDavis/polyform/formats/gltf"
	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/mat"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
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
	require.NotNil(t, doc.Skins[0].InverseBindMatrices)
	require.Len(t, doc.Skins[0].Joints, 3)
	assert.Equal(t, gltf.AccessorType_MAT4, doc.Accessors[*doc.Skins[0].InverseBindMatrices].Type)
	assert.Equal(t, 3, doc.Accessors[*doc.Skins[0].InverseBindMatrices].Count)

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

func writtenDocument(t *testing.T, scene gltf.PolyformScene, options *gltf.WriterOptions) *gltf.Gltf {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, gltf.WriteText(scene, &buf, options))
	doc, err := gltf.ParseGLTF(&buf)
	require.NoError(t, err)
	return doc
}

func namedNode(t *testing.T, doc *gltf.Gltf, name string) gltf.Node {
	t.Helper()
	for _, node := range doc.Nodes {
		if node.Name == name {
			return node
		}
	}
	t.Fatalf("no node named %q", name)
	return gltf.Node{}
}

func TestWrite_DescendantsAreSkinnedToTheirAncestorsSkeleton(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	hat := primitives.Cube{Width: 1, Height: 1, Depth: 1}.Welded()
	placed := trs.Position(vector3.New(1., 2., 3.))
	doc := writtenDocument(t, gltf.PolyformScene{Models: []*gltf.PolyformModel{{
		Name:     "cat",
		Skeleton: &skeleton,
		TRS:      &placed,
		Children: []*gltf.PolyformModel{
			{Name: "body", Mesh: limb.Mesh},
			{Name: "face", Children: []*gltf.PolyformModel{{Name: "eyes", Mesh: limb.Mesh}}},
			{Name: "hat", Mesh: &hat, TRS: &placed},
		},
	}}}, nil)

	require.Len(t, doc.Skins, 1)
	require.NotNil(t, doc.Skins[0].InverseBindMatrices)
	require.Len(t, doc.Animations, 1)
	assert.Len(t, doc.Animations[0].Channels, 2)
	for _, name := range []string{"body", "eyes"} {
		node := namedNode(t, doc, name)
		require.NotNil(t, node.Skin, name)
		assert.Equal(t, 0, *node.Skin)
		assert.NotContains(t, node.Children, doc.Skins[0].Joints[0])
	}
	assert.Nil(t, namedNode(t, doc, "hat").Skin)
	assert.Nil(t, namedNode(t, doc, "cat").Skin)
	assert.Contains(t, namedNode(t, doc, "cat").Children, doc.Skins[0].Joints[0])
}

func TestWrite_AChildsOwnSkeletonReplacesTheInheritedOne(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	own, err := rig.Chain("own", skeleton.Frames())
	require.NoError(t, err)
	placed := trs.Position(vector3.New(1., 0., 0.))
	doc := writtenDocument(t, gltf.PolyformScene{Models: []*gltf.PolyformModel{{
		Name:     "body",
		Mesh:     limb.Mesh,
		Skeleton: &skeleton,
		Children: []*gltf.PolyformModel{
			{Name: "sleeve", Mesh: limb.Mesh},
			{Name: "rider", Mesh: limb.Mesh, Skeleton: &own, TRS: &placed, Children: []*gltf.PolyformModel{{Name: "cape", Mesh: limb.Mesh}}},
		},
	}}}, nil)

	require.Len(t, doc.Skins, 2)
	for name, root := range map[string]string{"body": "limb.0", "sleeve": "limb.0", "rider": "own.0", "cape": "own.0"} {
		node := namedNode(t, doc, name)
		require.NotNil(t, node.Skin, name)
		assert.Equal(t, root, doc.Nodes[doc.Skins[*node.Skin].Joints[0]].Name, name)
	}
}

func TestWrite_CollapsingInstancesKeepsInheritedSkins(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	doc := writtenDocument(t, gltf.PolyformScene{Models: []*gltf.PolyformModel{{
		Name:     "body",
		Mesh:     limb.Mesh,
		Skeleton: &skeleton,
		Children: []*gltf.PolyformModel{{Name: "left", Mesh: limb.Mesh}, {Name: "right", Mesh: limb.Mesh}},
	}}}, &gltf.WriterOptions{GpuInstancingStrategy: gltf.WriterInstancingStrategy_Collapse})

	for _, name := range []string{"left", "right"} {
		assert.NotNil(t, namedNode(t, doc, name).Skin, name)
		count := 0
		for _, node := range doc.Nodes {
			if node.Name == name {
				count++
			}
		}
		assert.Equal(t, 1, count, name)
	}
	assert.Empty(t, doc.ExtensionsUsed)
}

func TestWrite_MovingAModelBelowItsSkeletonFails(t *testing.T) {
	placed := trs.Position(vector3.New(1., 0., 0.))
	slide := func(target *gltf.PolyformModel) []gltf.PolyformAnimation {
		return []gltf.PolyformAnimation{{Name: "slide", Channels: []gltf.PolyformAnimationChannel{{
			Target:     target,
			TargetPath: gltf.AnimationChannelTargetPath_TRANSLATION,
			Sampler: gltf.PolyformAnimationSampler{
				Interpolation: gltf.AnimationSamplerInterpolation_LINEAR,
				Times:         []float64{0, 2},
				Data:          gltf.Vector3AnimationSamplerData{vector3.Zero[float64](), vector3.Up[float64]()},
			},
		}}}}
	}
	for name, change := range map[string]func(group, body *gltf.PolyformModel) []gltf.PolyformAnimation{
		"placed":        func(_, body *gltf.PolyformModel) []gltf.PolyformAnimation { body.TRS = &placed; return nil },
		"parent placed": func(group, _ *gltf.PolyformModel) []gltf.PolyformAnimation { group.TRS = &placed; return nil },
		"instanced": func(_, body *gltf.PolyformModel) []gltf.PolyformAnimation {
			body.GpuInstances = []trs.TRS{placed}
			return nil
		},
		"animated":        func(_, body *gltf.PolyformModel) []gltf.PolyformAnimation { return slide(body) },
		"parent animated": func(group, _ *gltf.PolyformModel) []gltf.PolyformAnimation { return slide(group) },
	} {
		t.Run(name, func(t *testing.T) {
			limb, skeleton := skinnedLimb(t)
			body := &gltf.PolyformModel{Name: "body", Mesh: limb.Mesh}
			group := &gltf.PolyformModel{Name: "group", Children: []*gltf.PolyformModel{body}}
			cat := &gltf.PolyformModel{Name: "cat", Skeleton: &skeleton, Children: []*gltf.PolyformModel{group}}
			scene := gltf.PolyformScene{Models: []*gltf.PolyformModel{cat}, Animations: change(group, body)}
			assert.ErrorContains(t, gltf.WriteText(scene, &bytes.Buffer{}, nil), `"body" is skinned to the skeleton of "cat"`)
		})
	}

	limb, skeleton := skinnedLimb(t)
	cat := &gltf.PolyformModel{Name: "cat", Skeleton: &skeleton, TRS: &placed, Children: []*gltf.PolyformModel{{Name: "body", Mesh: limb.Mesh}}}
	assert.NoError(t, gltf.WriteText(gltf.PolyformScene{Models: []*gltf.PolyformModel{cat}, Animations: slide(cat)}, &bytes.Buffer{}, nil))
}

func nodeWorld(t *testing.T, doc *gltf.Gltf, name string) mat.Matrix4x4 {
	t.Helper()
	world := mat.Identity()
	at := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
	require.GreaterOrEqual(t, at, 0, name)
	for at >= 0 {
		node := doc.Nodes[at]
		local := trs.Identity()
		if node.Translation != nil {
			local = local.SetTranslation(vector3.New(node.Translation[0], node.Translation[1], node.Translation[2]))
		}
		if node.Rotation != nil {
			r := *node.Rotation
			local = local.SetRotation(quaternion.New(vector3.New(r[0], r[1], r[2]), r[3]))
		}
		if node.Scale != nil {
			local = local.SetScale(vector3.New(node.Scale[0], node.Scale[1], node.Scale[2]))
		}
		world = local.Matrix().Multiply(world)
		at = slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return slices.Contains(n.Children, at) })
	}
	return world
}

func TestWrite_AttachedModelsHangFromTheirJointWhereTheyWerePlaced(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	joint, err := skeleton.At(1)
	require.NoError(t, err)
	hat := primitives.Cube{Width: 1, Height: 1, Depth: 1}.Welded()
	catAt := trs.Position(vector3.New(5., 0., 0.))
	hatAt := trs.New(vector3.New(1., 2., 3.), quaternion.FromTheta(0.5, vector3.Up[float64]()), vector3.New(2., 2., 2.))
	want := catAt.Multiply(hatAt)

	for name, options := range map[string]*gltf.WriterOptions{
		"default":  nil,
		"collapse": {GpuInstancingStrategy: gltf.WriterInstancingStrategy_Collapse},
	} {
		t.Run(name, func(t *testing.T) {
			doc := writtenDocument(t, gltf.PolyformScene{Models: []*gltf.PolyformModel{{
				Name:     "cat",
				Skeleton: &skeleton,
				TRS:      &catAt,
				Children: []*gltf.PolyformModel{
					{Name: "body", Mesh: limb.Mesh},
					{Name: "hat", Mesh: &hat, TRS: &hatAt, Joint: &joint, Children: []*gltf.PolyformModel{{Name: "feather"}}},
				},
			}}}, options)

			holder := namedNode(t, doc, joint.Name)
			hanger := doc.Nodes[holder.Children[len(holder.Children)-1]]
			require.Len(t, hanger.Children, 1)
			assert.Equal(t, "hat", doc.Nodes[hanger.Children[0]].Name)
			assert.Nil(t, namedNode(t, doc, "hat").Skin)
			for _, model := range []string{"hat", "feather"} {
				got := nodeWorld(t, doc, model)
				for _, p := range []vector3.Float64{vector3.Zero[float64](), vector3.Right[float64](), vector3.Up[float64]()} {
					assert.InDelta(t, 0, want.MulPosition(p).Distance(got.MulPosition(p)), 1e-6)
				}
			}
			hats := 0
			for _, node := range doc.Nodes {
				if node.Name == "hat" {
					hats++
				}
			}
			assert.Equal(t, 1, hats)
		})
	}
}

func TestWrite_AttachedModelsKeepTheirOwnAnimationAndInstances(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	hat := primitives.Cube{Width: 1, Height: 1, Depth: 1}.Welded()
	attached := &gltf.PolyformModel{
		Name: "hat", Mesh: &hat, Joint: &skeleton,
		GpuInstances: []trs.TRS{trs.Position(vector3.New(1., 0., 0.)), trs.Position(vector3.New(-1., 0., 0.))},
	}
	scene := gltf.PolyformScene{
		Models: []*gltf.PolyformModel{{Name: "cat", Skeleton: &skeleton, Children: []*gltf.PolyformModel{{Name: "body", Mesh: limb.Mesh}, attached}}},
	}

	expanded := writtenDocument(t, scene, &gltf.WriterOptions{GpuInstancingStrategy: gltf.WriterInstancingStrategy_Expand})
	hangers := 0
	for _, node := range expanded.Nodes {
		if node.Name == "hat on limb.0" {
			hangers++
		}
	}
	assert.Equal(t, 2, hangers)

	attached.GpuInstances = nil
	scene.Animations = []gltf.PolyformAnimation{{Name: "spin", Channels: []gltf.PolyformAnimationChannel{{
		Target:     attached,
		TargetPath: gltf.AnimationChannelTargetPath_TRANSLATION,
		Sampler: gltf.PolyformAnimationSampler{
			Interpolation: gltf.AnimationSamplerInterpolation_LINEAR,
			Times:         []float64{0, 2},
			Data:          gltf.Vector3AnimationSamplerData{vector3.Zero[float64](), vector3.Up[float64]()},
		},
	}}}}
	doc := writtenDocument(t, scene, nil)
	spin := doc.Animations[slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "spin" })]
	assert.Equal(t, "hat", doc.Nodes[*spin.Channels[0].Target.Node].Name)
}

func TestWrite_AttachingToAMissingJointFails(t *testing.T) {
	limb, skeleton := skinnedLimb(t)
	hat := primitives.Cube{Width: 1, Height: 1, Depth: 1}.Welded()
	other := rig.Joint{Name: "tail.0"}
	for name, tc := range map[string]struct {
		model *gltf.PolyformModel
		err   string
	}{
		"not in the skeleton": {
			model: &gltf.PolyformModel{Name: "cat", Skeleton: &skeleton, Children: []*gltf.PolyformModel{{Name: "hat", Mesh: &hat, Joint: &other}}},
			err:   `model "hat" moves with joint "tail.0", which the skeleton of "cat" does not have`,
		},
		"parent without a skeleton": {
			model: &gltf.PolyformModel{Name: "cat", Children: []*gltf.PolyformModel{{Name: "hat", Mesh: &hat, Joint: &skeleton}}},
			err:   `model "hat" moves with joint "limb.0", but its parent "cat" has no skeleton`,
		},
		"no parent": {
			model: &gltf.PolyformModel{Name: "hat", Mesh: &hat, Joint: &skeleton},
			err:   `model "hat" moves with joint "limb.0", but it has no parent with a skeleton`,
		},
		"skinned": {
			model: &gltf.PolyformModel{Name: "cat", Skeleton: &skeleton, Children: []*gltf.PolyformModel{{Name: "body", Mesh: limb.Mesh, Joint: &skeleton}}},
			err:   `model "body" is skinned to the skeleton of "cat", so "body" can not also move with one of its joints`,
		},
		"skinned below": {
			model: &gltf.PolyformModel{Name: "cat", Skeleton: &skeleton, Children: []*gltf.PolyformModel{{Name: "bag", Joint: &skeleton, Children: []*gltf.PolyformModel{{Name: "body", Mesh: limb.Mesh}}}}},
			err:   `model "body" is skinned to the skeleton of "cat", so "bag" can not also move with one of its joints`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := gltf.WriteBinary(gltf.PolyformScene{Models: []*gltf.PolyformModel{tc.model}}, io.Discard, nil)
			assert.ErrorContains(t, err, tc.err)
		})
	}
}
