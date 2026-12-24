package rig_test

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/primitives"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/polyform/nodes/nodetest"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chain(t *testing.T, name string, points ...vector3.Float64) rig.Joint {
	t.Helper()
	joint, err := rig.Chain(name, geometry.FrameTRSs(geometry.PathFrames(points, false)))
	require.NoError(t, err)
	return joint
}

func readSkin(t *testing.T, m modeling.Mesh) rig.Skin {
	t.Helper()
	skin, err := rig.ReadSkin(m)
	require.NoError(t, err)
	return skin
}

func weightsByJoint(t *testing.T, m modeling.Mesh, vertex int) map[int]float64 {
	t.Helper()
	weights := make(map[int]float64)
	for _, influence := range readSkin(t, m)[vertex] {
		weights[influence.Joint] = influence.Weight
	}
	return weights
}

func TestChainNamesJointsAndEndsEachBoneOnTheNext(t *testing.T) {
	spine := chain(t, "spine", vector3.New(0., 0., 0.), vector3.New(0., 1., 0.), vector3.New(1., 1., 0.))

	joints, parents := spine.Flatten()
	require.Len(t, joints, 3)
	assert.Equal(t, []int{-1, 0, 1}, parents)
	assert.Equal(t, "spine.0", joints[0].Name)
	assert.Equal(t, "spine.2", joints[2].Name)
	assert.InDelta(t, 1, joints[0].Length, 1e-9)
	assert.Zero(t, joints[2].Length)
	for i := range 2 {
		tip := joints[i].Bone().GetEndPoint()
		assert.InDelta(t, 0, tip.Distance(joints[i+1].Rest.Position()), 1e-9, "bone %d", i)
	}
}

func TestChainNeedsAFrame(t *testing.T) {
	_, err := rig.Chain("empty", nil)
	assert.Error(t, err)
}

func TestAttachParentsEachChildToTheNearestJointOfTheParent(t *testing.T) {
	spine := chain(t, "spine", vector3.New(0., 0., 0.), vector3.New(0., 1., 0.))
	tail := chain(t, "tail", vector3.New(0., -0.2, -0.4), vector3.New(0., -0.3, -0.8))
	leg := chain(t, "leg", vector3.New(0.5, -0.5, 0.), vector3.New(0.6, -1., 0.))

	skeleton, err := spine.Attach(tail, leg)
	require.NoError(t, err)

	joints, parents := skeleton.Flatten()
	for i, joint := range joints {
		if joint.Name == "tail.0" || joint.Name == "leg.0" {
			assert.Equal(t, "spine.0", joints[parents[i]].Name, joint.Name)
		}
	}
	assert.Equal(t, 6, skeleton.Count())
	assert.Equal(t, 2, spine.Count(), "the parent is left as it was")
}

func TestAttachRejectsTwoJointsWithOneName(t *testing.T) {
	arm := chain(t, "arm", vector3.New(0., 0., 0.), vector3.New(1., 0., 0.))
	_, err := arm.Attach(arm)
	assert.ErrorContains(t, err, "arm.0")
}

func TestMirrorReflectsBonesAndRenames(t *testing.T) {
	arm := chain(t, "arm.L", vector3.New(0.5, 1., 0.2), vector3.New(1.5, 0.5, 0.4))

	mirrored, err := arm.Mirror(vector3.Right[float64](), ".L", ".R")
	require.NoError(t, err)

	assert.Equal(t, "arm.R.0", mirrored.Name)
	assert.InDelta(t, 0, mirrored.Rest.Position().Distance(vector3.New(-0.5, 1., 0.2)), 1e-9)
	assert.InDelta(t, 0, mirrored.Bone().GetEndPoint().Distance(vector3.New(-1.5, 0.5, 0.4)), 1e-9)
}

func TestMirrorReflectsMotion(t *testing.T) {
	clip := rig.Clip{Name: "wave", Duration: 1}
	arm := chain(t, "arm.L", vector3.New(0.5, 0., 0.), vector3.New(1.5, 0., 0.))
	arm.Motion = []rig.Track{{Clip: clip, Rotations: []quaternion.Quaternion{quaternion.FromTheta(0.5, vector3.Up[float64]())}}}
	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.New(1.5, 0., 0.)},
	}, nil, nil)
	mesh = rig.Skin{{{Joint: 0, Weight: 1}}}.Write(mesh, 4)

	mirrored, err := arm.Mirror(vector3.Right[float64](), ".L", ".R")
	require.NoError(t, err)
	posed, err := arm.Pose(mesh, clip, 0)
	require.NoError(t, err)
	mirroredMesh := mesh.SetFloat3Attribute(modeling.PositionAttribute, []vector3.Float64{vector3.New(-1.5, 0., 0.)})
	posedMirror, err := mirrored.Pose(mirroredMesh, clip, 0)
	require.NoError(t, err)

	tip := posed.Float3Attribute(modeling.PositionAttribute).At(0)
	mirroredTip := posedMirror.Float3Attribute(modeling.PositionAttribute).At(0)
	assert.Greater(t, tip.Distance(vector3.New(1.5, 0., 0.)), 0.1, "the clip moves the tip")
	assert.InDelta(t, 0, mirroredTip.Distance(vector3.New(-tip.X(), tip.Y(), tip.Z())), 1e-9)
}

func TestTrackTurnsAtConstantAngularSpeed(t *testing.T) {
	axis := vector3.Up[float64]()
	start := quaternion.Identity()
	end := quaternion.FromTheta(2*math.Pi/3, axis)
	want := quaternion.FromTheta(math.Pi/6, axis)
	for _, q := range []quaternion.Quaternion{end, quaternion.New(end.Dir().Scale(-1), -end.W())} {
		got := rig.Track{Rotations: []quaternion.Quaternion{start, q}}.At(.25)
		require.InDelta(t, 1., got.Dot(want), 1e-9)
	}
}

func angleOf(t *testing.T, joint rig.Joint, clip rig.Clip, key int) float64 {
	t.Helper()
	track, ok := joint.Track(clip)
	require.True(t, ok, joint.Name)
	return 2 * math.Acos(track.Rotations[key].W())
}

func TestAnimateChainSpreadsTheBendOverItsBones(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))

	animated, err := limb.AnimateChain(clip, []float64{0, 1}, vector3.Up[float64](), 0)
	require.NoError(t, err)

	joints, _ := animated.Flatten()
	assert.InDelta(t, 0.5, angleOf(t, joints[0], clip, 1), 1e-9)
	assert.InDelta(t, 0.5, angleOf(t, joints[1], clip, 1), 1e-9)
	_, moves := joints[2].Track(clip)
	assert.False(t, moves, "the end joint has no bone to turn")
	assert.Empty(t, limb.Motion, "the chain passed in is left as it was")
}

func TestAnimateChainFalloffMovesTheBendTowardTheTip(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))

	animated, err := limb.AnimateChain(clip, []float64{1}, vector3.Up[float64](), 1)
	require.NoError(t, err)

	joints, _ := animated.Flatten()
	_, moves := joints[0].Track(clip)
	assert.False(t, moves, "a joint with no share of the bend gets no track")
	assert.InDelta(t, 1, angleOf(t, joints[1], clip, 0), 1e-9)
}

func TestAnimateChainRefusesAClipTheChainAlreadyHas(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.))

	once, err := limb.AnimateChain(clip, []float64{1}, vector3.Up[float64](), 0)
	require.NoError(t, err)
	_, err = once.AnimateChain(clip, []float64{1}, vector3.Up[float64](), 0)
	assert.ErrorContains(t, err, "limb.0")

	other, err := once.AnimateChain(rig.Clip{Name: "idle", Duration: 3}, []float64{1}, vector3.Up[float64](), 0)
	require.NoError(t, err)
	assert.Len(t, other.Clips(), 2)
}

func TestLayerClipMask(t *testing.T) {
	a := rig.Clip{Name: "rest", Duration: 2}
	b := rig.Clip{Name: "turn", Duration: 1}
	dst := rig.Clip{Name: "together", Duration: 2}
	neutral := quaternion.Identity()
	turn := quaternion.FromTheta(.7, vector3.Up[float64]())
	tracks := []rig.Track{{Clip: a, Rotations: []quaternion.Quaternion{neutral, neutral}}, {Clip: b, Rotations: []quaternion.Quaternion{neutral, turn}}}
	root := rig.Joint{Name: "base", Motion: tracks, Children: []rig.Joint{{Name: "hinge", Motion: tracks}}}
	composed, err := root.LayerClip(a, b, dst, animation.Layer{Start: .5}, []string{"hinge"}, 5)
	require.NoError(t, err)
	_, err = root.LayerClip(a, b, dst, animation.Layer{}, []string{"hinge", "hnige"}, 5)
	require.ErrorContains(t, err, "hnige")
	require.Len(t, root.Children[0].Motion, 2)
	r, ok := composed.Track(dst)
	require.True(t, ok)
	require.Equal(t, neutral, r.Rotations[3])
	child, ok := composed.Children[0].Track(dst)
	require.True(t, ok)
	require.InDelta(t, 1., turn.Dot(child.Rotations[3]), 1e-8)
	require.Equal(t, neutral, child.Rotations[4])
	_, err = root.LayerClip(a, b, a, animation.Layer{}, nil, 5)
	require.Error(t, err)
}

func TestBindGeodesicDoesNotLeakAcrossAGap(t *testing.T) {
	box := primitives.Cube{Width: 0.4, Height: 2, Depth: 0.4, Dimensions: 6}.Welded()
	left := box.Translate(vector3.New(-0.3, 0., 0.))
	right := box.Translate(vector3.New(0.3, 0., 0.))
	skeleton, err := chain(t, "left", vector3.New(-0.3, -0.9, 0.), vector3.New(-0.3, 0.9, 0.)).Attach(
		chain(t, "right", vector3.New(0.3, -0.9, 0.), vector3.New(0.3, 0.9, 0.)),
	)
	require.NoError(t, err)
	joints, _ := skeleton.Flatten()
	require.Equal(t, "right.0", joints[2].Name)

	bound, err := rig.GeodesicBinder{VoxelSize: 0.05, MaxInfluences: 4}.Bind(left.Append(right), skeleton)
	require.NoError(t, err)
	require.NoError(t, readSkin(t, bound).Validate(skeleton.Count()))

	positions := bound.Float3Attribute(modeling.PositionAttribute)
	for v := range positions.Len() {
		weights := weightsByJoint(t, bound, v)
		if positions.At(v).X() < 0 {
			assert.InDelta(t, 1, weights[0], 1e-9, "vertex %d", v)
		} else {
			assert.InDelta(t, 1, weights[2], 1e-9, "vertex %d", v)
		}
	}
}

func TestBindGeodesicBlendsBetweenTheBonesOfAChain(t *testing.T) {
	box := primitives.Cube{Width: 0.4, Height: 0.4, Depth: 4, Dimensions: 16}.Welded()
	skeleton := chain(t, "limb", vector3.New(0., 0., -1.9), vector3.New(0., 0., 0.), vector3.New(0., 0., 1.9))

	bound, err := rig.GeodesicBinder{VoxelSize: 0.05, Stiffness: 0.2, MaxInfluences: 4}.Bind(box, skeleton)
	require.NoError(t, err)
	require.NoError(t, readSkin(t, bound).Validate(skeleton.Count()))

	positions := bound.Float3Attribute(modeling.PositionAttribute)
	for v := range positions.Len() {
		weights := weightsByJoint(t, bound, v)
		assert.Zero(t, weights[2], "the end joint moves nothing")
		switch z := positions.At(v).Z(); {
		case z < -1.5:
			assert.Greater(t, weights[0], 0.95, "vertex %d", v)
		case z > 1.5:
			assert.Greater(t, weights[1], 0.95, "vertex %d", v)
		case math.Abs(z) < 1e-9:
			assert.InDelta(t, 0.5, weights[0], 0.1, "vertex %d", v)
		}
	}
}

func TestBindGeodesicReadsInsideFromAField(t *testing.T) {
	box := primitives.Cube{Width: 0.4, Height: 0.4, Depth: 2, Dimensions: 8}.Welded()
	skeleton := chain(t, "limb", vector3.New(0., 0., -0.9), vector3.New(0., 0., 0.), vector3.New(0., 0., 0.9))
	inside := func(p vector3.Float64) float64 {
		return math.Max(math.Abs(p.X())-0.2, math.Max(math.Abs(p.Y())-0.2, math.Abs(p.Z())-1))
	}

	fromMesh, err := rig.GeodesicBinder{VoxelSize: 0.05, MaxInfluences: 4}.Bind(box, skeleton)
	require.NoError(t, err)
	fromField, err := rig.GeodesicBinder{VoxelSize: 0.05, MaxInfluences: 4, Inside: inside}.Bind(box, skeleton)
	require.NoError(t, err)

	for v := range box.AttributeLength() {
		assert.InDelta(t, weightsByJoint(t, fromMesh, v)[0], weightsByJoint(t, fromField, v)[0], 0.05, "vertex %d", v)
	}
}

func TestBindGeodesicRefusesAGridTooLargeToHold(t *testing.T) {
	box := primitives.Cube{Width: 10, Height: 10, Depth: 10}.Welded()
	skeleton := chain(t, "limb", vector3.New(0., 0., -1.), vector3.New(0., 0., 1.))
	_, err := rig.GeodesicBinder{VoxelSize: 0.001, MaxInfluences: 4}.Bind(box, skeleton)
	assert.ErrorContains(t, err, "voxels")
}

func TestSmoothSkinSpreadsWeightsAndKeepsThemNormalised(t *testing.T) {
	box := primitives.Cube{Width: 0.4, Height: 0.4, Depth: 4, Dimensions: 16}.Welded()
	skeleton := chain(t, "limb", vector3.New(0., 0., -1.9), vector3.New(0., 0., 0.), vector3.New(0., 0., 1.9))
	positions := box.Float3Attribute(modeling.PositionAttribute)
	hard := make(rig.Skin, positions.Len())
	for v := range hard {
		hard[v] = rig.Influences{{Joint: 0, Weight: 1}}
		if positions.At(v).Z() > 0 {
			hard[v][0].Joint = 1
		}
	}

	skin, err := hard.Smooth(box, 4, 0.5)
	require.NoError(t, err)
	smoothed := skin.Write(box, 4)
	require.NoError(t, readSkin(t, smoothed).Validate(skeleton.Count()))

	blended := 0
	for v := range positions.Len() {
		if w := weightsByJoint(t, smoothed, v)[0]; w > 0.01 && w < 0.99 {
			blended++
			assert.Less(t, math.Abs(positions.At(v).Z()), 1.5)
		}
	}
	assert.NotZero(t, blended)
}

func TestValidateSkinRejectsAJointTheSkeletonLacks(t *testing.T) {
	skin := rig.Skin{{{Joint: 3, Weight: 1}}}
	assert.ErrorContains(t, skin.Validate(2), "joint 3")
	assert.NoError(t, skin.Validate(4))
}

func TestPoseTurnsVerticesWithTheirJointAndItsParents(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))
	quarter := []quaternion.Quaternion{quaternion.Identity(), quaternion.FromTheta(math.Pi/2, vector3.Up[float64]())}
	limb.Motion = []rig.Track{{Clip: clip, Rotations: quarter}}

	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.New(0., 0., 0.5), vector3.New(0., 0., 1.5)},
	}, nil, nil)
	mesh = rig.Skin{{{Joint: 0, Weight: 1}}, {{Joint: 1, Weight: 1}}}.Write(mesh, 4)

	rest, err := limb.Pose(mesh, clip, 0)
	require.NoError(t, err)
	assert.InDelta(t, 0, rest.Float3Attribute(modeling.PositionAttribute).At(1).Distance(vector3.New(0., 0., 1.5)), 1e-9)

	posed, err := limb.Pose(mesh, clip, 1)
	require.NoError(t, err)
	positions := posed.Float3Attribute(modeling.PositionAttribute)
	local := limb.Rest.Rotation().Rotate(quaternion.FromTheta(math.Pi/2, vector3.Up[float64]()).Rotate(vector3.Forward[float64]()))
	assert.InDelta(t, 0, positions.At(0).Distance(local.Scale(0.5)), 1e-9)
	assert.InDelta(t, 0, positions.At(1).Distance(local.Scale(1.5)), 1e-9, "the child joint follows its parent")
}

func TestBindPartsGivesEachSurfaceToItsOwnChain(t *testing.T) {
	torso := chain(t, "torso", vector3.New(0., -0.5, 0.), vector3.New(0., 0.5, 0.))
	arm := chain(t, "arm", vector3.New(1., 0., 0.), vector3.New(2., 0., 0.))
	skeleton, err := torso.Attach(arm)
	require.NoError(t, err)
	sphere := func(center vector3.Float64, radius float64) func(vector3.Float64) float64 {
		return func(p vector3.Float64) float64 { return p.Distance(center) - radius }
	}

	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.New(-1., 0., 0.), vector3.New(2.5, 0., 0.), vector3.New(1., 0., 0.)},
	}, nil, nil)
	bound, err := rig.PartsBinder{
		Parts: []rig.Part{
			{Field: sphere(vector3.Zero[float64](), 1), Chain: torso},
			{Field: sphere(vector3.New(1.5, 0., 0.), 1), Chain: arm},
		},
		Blend:         0.1,
		MaxInfluences: 4,
	}.Bind(mesh, skeleton)
	require.NoError(t, err)
	require.NoError(t, readSkin(t, bound).Validate(skeleton.Count()))

	joints, _ := skeleton.Flatten()
	require.Equal(t, "arm.0", joints[2].Name)
	assert.InDelta(t, 1, weightsByJoint(t, bound, 0)[0], 1e-9)
	assert.InDelta(t, 1, weightsByJoint(t, bound, 1)[2], 1e-9)
	assert.InDelta(t, 0.5, weightsByJoint(t, bound, 2)[2], 1e-9, "a vertex on both surfaces is shared")
}

func TestBindPartsMergesPartsThatShareAJoint(t *testing.T) {
	torso := chain(t, "torso", vector3.New(0., -0.5, 0.), vector3.New(0., 0.5, 0.))
	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.Zero[float64]()},
	}, nil, nil)
	part := rig.Part{Field: func(vector3.Float64) float64 { return 0 }, Chain: torso}
	bound, err := rig.PartsBinder{Parts: []rig.Part{part, part}, MaxInfluences: 4}.Bind(mesh, torso)
	require.NoError(t, err)
	require.NoError(t, readSkin(t, bound).Validate(torso.Count()))
}

func TestBindPartsRejectsAChainTheSkeletonLacks(t *testing.T) {
	torso := chain(t, "torso", vector3.New(0., -0.5, 0.), vector3.New(0., 0.5, 0.))
	other := chain(t, "other", vector3.New(1., 0., 0.), vector3.New(2., 0., 0.))
	mesh := modeling.NewPointCloud(nil, map[string][]vector3.Float64{
		modeling.PositionAttribute: {vector3.Zero[float64]()},
	}, nil, nil)
	_, err := rig.PartsBinder{
		Parts: []rig.Part{{Field: func(vector3.Float64) float64 { return 0 }, Chain: other}},
	}.Bind(mesh, torso)
	assert.ErrorContains(t, err, "other.0")
}

func TestSkeletonFramesNodeFollowsJointOrder(t *testing.T) {
	limb := chain(t, "limb", vector3.New(0., 0., 0.), vector3.New(0., 0., 1.))
	node := nodetest.NewNode(rig.SkeletonFramesNode{Skeleton: nodetest.NewPortValue(limb)})
	assert.Equal(t, []string{"limb.0", "limb.1"}, nodes.GetNodeOutputPort[[]string](node, "Names").Value())
	assert.Equal(t, []float64{1, 0}, nodes.GetNodeOutputPort[[]float64](node, "Lengths").Value())
	frames := nodes.GetNodeOutputPort[[]trs.TRS](node, "Frames").Value()
	require.Len(t, frames, 2)
	assert.Equal(t, vector3.New(0., 0., 1.), frames[1].Position())
}
