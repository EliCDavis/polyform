package motion_test

import (
	"math"
	"testing"

	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/motion"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func limb(t *testing.T, points ...vector3.Float64) rig.Joint {
	t.Helper()
	joint, err := rig.Chain("limb", geometry.FrameTRSs(geometry.PathFrames(points, false)))
	require.NoError(t, err)
	return joint
}

func angleOf(t *testing.T, joint rig.Joint, clip rig.Clip, key int) float64 {
	t.Helper()
	track, ok := joint.Track(clip)
	require.True(t, ok, joint.Name)
	return 2 * math.Acos(track.Rotations[key].Val().W())
}

func TestBendSpreadsOverTheBones(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	chain := limb(t, vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))
	angle := animation.Curve{animation.NewFrame(0, 0.), animation.NewFrame(0.2, 1.), animation.NewFrame(1, 0.)}

	bent, err := motion.Bend{Angle: angle, Axis: vector3.Up[float64]()}.Apply(chain, clip)
	require.NoError(t, err)

	joints, _ := bent.Flatten()
	require.Len(t, joints, 3)
	assert.InDelta(t, 0.5, angleOf(t, joints[0], clip, 1), 1e-9)
	assert.InDelta(t, 0.5, angleOf(t, joints[1], clip, 1), 1e-9)
	assert.Equal(t, 0.2, joints[0].Motion[0].Rotations[1].Time())
	_, moves := joints[2].Track(clip)
	assert.False(t, moves, "the end joint has no bone to turn")
	assert.Empty(t, chain.Clips(), "the chain passed in is left as it was")
}

func TestBendFalloffGathersTowardTheTip(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	chain := limb(t, vector3.New(0., 0., 0.), vector3.New(0., 0., 1.), vector3.New(0., 0., 2.))

	bent, err := motion.Bend{Angle: animation.Curve{animation.NewFrame(0, 1.)}, Axis: vector3.Up[float64](), Falloff: 1}.Apply(chain, clip)
	require.NoError(t, err)

	joints, _ := bent.Flatten()
	_, moves := joints[0].Track(clip)
	assert.False(t, moves, "a joint with no share of the bend gets no track")
	assert.InDelta(t, 1, angleOf(t, joints[1], clip, 0), 1e-9)
}

func TestBendRefusesAClipTheChainAlreadyHas(t *testing.T) {
	clip := rig.Clip{Name: "bend", Duration: 1}
	bend := motion.Bend{Angle: animation.Curve{animation.NewFrame(0, 1.)}, Axis: vector3.Up[float64]()}

	once, err := bend.Apply(limb(t, vector3.New(0., 0., 0.), vector3.New(0., 0., 1.)), clip)
	require.NoError(t, err)
	_, err = bend.Apply(once, clip)
	assert.ErrorContains(t, err, "limb.0")

	other, err := bend.Apply(once, rig.Clip{Name: "idle", Duration: 3})
	require.NoError(t, err)
	assert.Len(t, other.Clips(), 2)
}
