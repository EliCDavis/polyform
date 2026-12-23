package lang_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/EliCDavis/polyform/formats/gltf"
	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/stretchr/testify/require"
)

func TestDeformationExample(t *testing.T) {
	testDeformation(t, false)
}

// Keep explicit uniform baking readable in graphs created before exact composition.
func TestDeformationUniformDrive(t *testing.T) {
	testDeformation(t, true)
}

func testDeformation(t *testing.T, uniform bool) {
	src, err := os.ReadFile("testdata/deformation.pf")
	require.NoError(t, err)
	source := string(src)
	if uniform {
		source = strings.Replace(source, "Response: response)", "Response: response, Duration: 2.0, Samples: 41)", 1)
	}
	instance, warnings, err := lang.Build(source, config())
	require.NoError(t, err)
	require.Empty(t, warnings)
	buf := glb(t, instance, "demo")
	for _, id := range instance.NodeIds() {
		n := instance.Node(id)
		for port, output := range n.Outputs() {
			if observed, ok := output.(nodes.ObservableExecution); ok {
				require.Empty(t, observed.ExecutionReport().Errors, "%T.%s", n, port)
			}
		}
	}
	n := int(binary.LittleEndian.Uint32(buf[12:]))
	var doc struct {
		Meshes []gltf.Mesh
		Nodes  []struct {
			Name                         string
			Translation, Scale, Rotation []float64
		}
		Animations []gltf.Animation
		Accessors  []struct {
			Count                  int
			Type                   string
			BufferView, ByteOffset int
		}
		BufferViews []struct{ ByteOffset int }
	}
	require.NoError(t, json.Unmarshal(buf[20:20+n], &doc))
	require.Len(t, doc.Meshes, 2)
	for _, m := range doc.Meshes {
		p := m.Primitives[0]
		require.Len(t, p.Targets, 2)
		for _, target := range p.Targets {
			pos, ok := target["POSITION"]
			require.True(t, ok)
			require.Equal(t, doc.Accessors[p.Attributes["POSITION"]].Count, doc.Accessors[pos].Count)
			require.Equal(t, "VEC3", doc.Accessors[pos].Type)
		}
	}
	require.Len(t, doc.Animations, 1)
	a := doc.Animations[0]
	require.Len(t, a.Channels, 3)
	for _, ch := range a.Channels {
		s := a.Samplers[ch.Sampler]
		if ch.Target.Path == "rotation" {
			pivot := doc.Nodes[*ch.Target.Node]
			require.Equal(t, "Hinge", pivot.Name)
			require.Equal(t, []float64{0, -1, 0}, pivot.Translation)
			if pivot.Scale != nil {
				require.Equal(t, []float64{1, 1, 1}, pivot.Scale)
			}
			if pivot.Rotation != nil {
				require.Equal(t, []float64{0, 0, 0, 1}, pivot.Rotation)
			}
			require.Equal(t, 41, doc.Accessors[s.Output].Count)
			continue
		}
		require.Equal(t, gltf.AnimationChannelTargetPath_WEIGHTS, ch.Target.Path)
		require.Equal(t, 5, doc.Accessors[s.Input].Count)
		out := doc.Accessors[s.Output]
		require.Equal(t, "SCALAR", out.Type)
		require.Equal(t, 10, out.Count)
		start := 28 + n + doc.BufferViews[out.BufferView].ByteOffset + out.ByteOffset
		for i, want := range []float64{0, 0, 1, .45, 1 - .8*.55/.75, 1, .2, .8, 0, 0} {
			got := math.Float32frombits(binary.LittleEndian.Uint32(buf[start+4*i:]))
			require.InDelta(t, want, got, 1e-5)
		}
	}
}

func TestLayerAndTransferPF(t *testing.T) {
	instance, warnings, err := lang.Build(`root := rig.JointChain(Name: "arm", Frames: [trs.New(Position: (0,0,0)),trs.New(Position: (0,1,0))])
base := animation.Clip(Name: "rest", Duration: 2.0)
turn := animation.Clip(Name: "turn", Duration: 1.0)
combo := animation.Clip(Name: "composed", Duration: 2.0)
still := animation.AnimateChain(Chain: root, Clip: base.Clip, Angles: [0.0,0.0], Axis: (0,0,1))
active := animation.AnimateChain(Chain: still, Clip: turn.Clip, Angles: [0.0,0.25,0.0], Axis: (1,0,0))
skeleton := animation.LayerClip(Skeleton: active, Base: base.Clip, Overlay: turn.Clip, Result: combo.Clip, Layer: animation.Layer(Repeat: true), Joints: ["arm.0"], Samples: 17)
body := primitives.UvSphere(Radius: 1, Columns: 12, Rows: 8)
part := rig.SkinPart(Field: sdf.Sphere(Radius: 1), Chain: skeleton)
skin := rig.BindSkinParts(Mesh: body, Skeleton: skeleton, Parts: [part])
piece := primitives.UvSphere(Radius: 1.1, Columns: 10, Rows: 6)
map := surface.BindMesh(Surface: body, Attachment: piece)
out := rig.TransferWeights(Source: skin, Destination: piece, Binding: map)
result := Producer(Name: "attached", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: out, Skeleton: skeleton)]))`, config())
	require.NoError(t, err)
	require.Empty(t, warnings)
	buf := glb(t, instance, "attached")
	require.Contains(t, string(buf[20:20+int(binary.LittleEndian.Uint32(buf[12:]))]), "composed")
}

func TestSurfaceSampleToMeshAttribute(t *testing.T) {
	instance, warnings, err := lang.Build(`base := primitives.UvSphere(Radius: 1, Columns: 12, Rows: 8)
marker := primitives.UvSphere(Radius: 1.1, Columns: 8, Rows: 6)
binding := surface.BindMesh(Surface: base, Attachment: marker)
sampled := surface.SampleAttribute3D(Binding: binding, Source: base, Attribute: "Position")
projected := modeling.SetAttribute3D(Mesh: marker, Attribute: "Position", Data: sampled)
result := Producer(Name: "projected", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: projected)]))`, config())
	require.NoError(t, err)
	require.Empty(t, warnings)
	require.NotEmpty(t, glb(t, instance, "projected"))
}

func morphClip(channel string) string {
	return `base := primitives.UvSphere(Radius: 1, Columns: 12, Rows: 8)
wide := morph.Target(Name: "Wide", Base: base, Shape: primitives.UvSphere(Radius: 1.2, Columns: 12, Rows: 8))
tall := morph.Target(Name: "Tall", Base: base, Shape: primitives.UvSphere(Radius: 1.4, Columns: 12, Rows: 8))
ramp := animation.FloatCurve(Times: [0.0,1.0], Values: [0.0,1.0])
one := gltf.Model(Name: "One", Mesh: base, MorphTargets: [wide])
two := gltf.Model(Name: "Two", Mesh: base, MorphTargets: [wide,tall])
channel := gltf.MorphAnimationChannel(` + channel + `)
clip := gltf.Animation(Name: "Clip", Channels: [channel])
result := Producer(Name: "demo", Manifest: gltf.Manifest(Models: [one,two], Animations: [clip]))`
}

func morphChannelErrors(t *testing.T, channel string) []string {
	instance, _, err := lang.Build(morphClip(channel), config())
	require.NoError(t, err)
	var errors []string
	for _, id := range instance.NodeIds() {
		for _, output := range instance.Node(id).Outputs() {
			if channel, ok := output.(nodes.Output[gltf.PolyformAnimationChannel]); ok {
				channel.Value()
				errors = append(errors, channel.(nodes.ObservableExecution).ExecutionReport().Errors...)
			}
		}
	}
	return errors
}

func TestMorphChannelNeedsAMorphOnlyWhenAmbiguous(t *testing.T) {
	require.Empty(t, morphChannelErrors(t, "Model: one, Curve: ramp"))
	require.Empty(t, morphChannelErrors(t, "Model: two, Morph: tall, Curve: ramp"))
	require.Equal(t, []string{`model "Two" has 2 morph targets, wire the one to move`}, morphChannelErrors(t, "Model: two, Curve: ramp"))
	require.Equal(t, []string{`morph target "Tall" is not one of model "One"'s`}, morphChannelErrors(t, "Model: one, Morph: tall, Curve: ramp"))
}
