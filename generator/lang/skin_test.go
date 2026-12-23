package lang_test

import (
	"testing"

	"github.com/EliCDavis/polyform/generator/lang"
	_ "github.com/EliCDavis/polyform/math/sdf"
	_ "github.com/EliCDavis/polyform/math/trs"
	_ "github.com/EliCDavis/polyform/modeling/rig/animation"
	"github.com/stretchr/testify/require"
)

func TestSkinEditingPipeline(t *testing.T) {
	instance, _, err := lang.Build(`graph Pack(Skin rig.SkinWeights, Limb rig.Joint) (Out modeling.Mesh) {
    smoothed := rig.DiffuseSkin(Skin: Skin, Iterations: 2)
    limb := rig.DiffuseChain(Skin: smoothed, Chain: Limb, Support: "root.0")
    Out = rig.PruneSkin(Skin: limb, Groups: [Limb])
}
root := rig.JointChain(Name: "root", Frames: [trs.New(Position: (0,0,0)),trs.New(Position: (0,1,0))])
limb := rig.JointChain(Name: "arm", Frames: [trs.New(Position: (0,1,0)),trs.New(Position: (1,1,0))])
tree := rig.Attach(Parent: root, Children: [limb])
part := rig.SkinPart(Field: sdf.Sphere(Radius: 1), Chain: tree)
mesh := rig.BindSkinParts(Mesh: primitives.UvSphere(Radius: 1, Columns: 12, Rows: 6), Skeleton: tree, Parts: [part])
working := rig.EditSkin(Mesh: mesh, Skeleton: tree)
packed := Pack(Skin: working, Limb: limb)
preview := rig.PreviewSkin(Skin: working, Packed: packed, Clip: animation.Clip(Name: "sample").Clip, HeatScale: 0.05)
out := Producer(Name: "check", Manifest: gltf.Manifest(Models: [gltf.Model(Mesh: preview)]))`, config())
	require.NoError(t, err)
	require.NotEmpty(t, glb(t, instance, "check"))
}
