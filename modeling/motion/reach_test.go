package motion_test

import (
	"math"
	"slices"
	"testing"

	"github.com/EliCDavis/polyform/math/quaternion"
	"github.com/EliCDavis/polyform/math/trs"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/motion"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var step = rig.Clip{Name: "step", Duration: 1}

func bone(t *testing.T, name string, points ...vector3.Float64) rig.Joint {
	t.Helper()
	frames := make([]trs.TRS, len(points))
	for i, p := range points {
		frames[i] = trs.Position(p)
	}
	joint, err := rig.Chain(name, frames)
	require.NoError(t, err)
	return joint
}

func attach(t *testing.T, parent rig.Joint, children ...rig.Joint) rig.Joint {
	t.Helper()
	joint, err := parent.Attach(children...)
	require.NoError(t, err)
	return joint
}

// Hips, then a thigh, shin and foot that are separate chains with end markers between them.
func leg(t *testing.T, hips rig.Joint) rig.Joint {
	t.Helper()
	hip, knee, ankle, toe := vector3.New(0.2, 2., 0.), vector3.New(0.2, 1., 0.3), vector3.New(0.2, 0.2, 0.), vector3.New(0.2, 0., 0.4)
	shin := attach(t, bone(t, "shin", knee, ankle), bone(t, "foot", ankle, toe))
	return attach(t, hips, attach(t, bone(t, "thigh", hip, knee), shin))
}

func keys[T any](duration float64, values ...T) animation.Frames[T] {
	return animation.UniformFrames(values, duration)
}

func named(name string) rig.Joint {
	return rig.Joint{Name: name}
}

type posed map[string]trs.TRS

func pose(t *testing.T, skeleton rig.Joint, time float64) posed {
	t.Helper()
	joints, _ := skeleton.Flatten()
	out := make(posed)
	for i, m := range skeleton.WorldMatrices(step, time) {
		world, err := trs.FromMatrix(m)
		require.NoError(t, err)
		out[joints[i].Name] = world
	}
	return out
}

func assertNear(t *testing.T, want, got vector3.Float64, delta float64) {
	t.Helper()
	assert.InDelta(t, 0, want.Distance(got), delta, "want %v, got %v", want, got)
}

func TestReachPlacesTheEndJoint(t *testing.T) {
	skeleton := leg(t, bone(t, "hips", vector3.New(0., 2., 0.)))
	path := keys(1, vector3.New(0.2, 0.2, 0.), vector3.New(0.2, 0.4, 0.9), vector3.New(0.7, 0.5, -0.6))

	reached, err := motion.Reach{End: named("foot.0"), Positions: path}.Apply(skeleton, step)
	require.NoError(t, err)

	rest := pose(t, skeleton, 0)
	for i, target := range path.Values() {
		at := pose(t, reached, path.Times()[i])
		assertNear(t, target, at["foot.0"].Position(), 1e-9)
		assert.InDelta(t,
			rest["thigh.0"].Position().Distance(rest["shin.0"].Position()),
			at["thigh.0"].Position().Distance(at["shin.0"].Position()), 1e-9)
		middle := at["thigh.0"].Position().Midpoint(target)
		assert.Greater(t, at["shin.0"].Position().Z(), middle.Z(), "the knee stays in front")
	}
	assert.Empty(t, skeleton.Clips(), "the skeleton passed in is left as it was")
}

func TestReachAtRestChangesNothing(t *testing.T) {
	skeleton := leg(t, bone(t, "hips", vector3.New(0., 2., 0.)))
	reached, err := motion.Reach{
		End:       named("foot.0"),
		Positions: keys(1, vector3.New(0.2, 0.2, 0.)),
		Rotations: keys(1, quaternion.Identity()),
	}.Apply(skeleton, step)
	require.NoError(t, err)

	joints, _ := reached.Flatten()
	moved := 0
	for _, joint := range joints {
		if track, ok := joint.Track(step); ok {
			moved++
			assert.InDelta(t, 1, math.Abs(track.Rotations[0].Val().W()), 1e-12, joint.Name)
		}
	}
	assert.Equal(t, 3, moved)
}

func TestReachHoldsTheEndWhileTheBodyMoves(t *testing.T) {
	hips, err := bone(t, "hips", vector3.New(0., 2., 0.), vector3.New(0., 2., 1.)).AddTrack(rig.Track{
		Clip:         step,
		Translations: keys(1, vector3.Zero[float64](), vector3.New(0.05, -0.2, 0.1), vector3.New(0., -0.1, 0.)),
		Rotations: keys(1,
			quaternion.Identity(),
			quaternion.FromTheta(0.3, vector3.Up[float64]()),
			quaternion.FromTheta(0.2, vector3.Right[float64]()),
			quaternion.FromTheta(-0.3, vector3.Forward[float64]()),
		),
	})
	require.NoError(t, err)
	skeleton := leg(t, hips)
	planted := vector3.New(0.2, 0.2, 0.)
	tilt := quaternion.FromTheta(0.4, vector3.Right[float64]())

	reached, err := motion.Reach{
		End:       named("foot.0"),
		Positions: keys(1, planted),
		Rotations: keys(1, tilt),
	}.Apply(skeleton, step)
	require.NoError(t, err)

	joints, _ := skeleton.Flatten()
	foot := joints[slices.IndexFunc(joints, func(j rig.Joint) bool { return j.Name == "foot.0" })]
	want := tilt.Multiply(foot.Rest.Rotation())
	for _, time := range []float64{0, 1. / 3, 0.5, 2. / 3, 1} {
		at := pose(t, reached, time)
		assertNear(t, planted, at["foot.0"].Position(), 1e-9)
		assert.InDelta(t, 1, math.Abs(want.Dot(at["foot.0"].Rotation())), 1e-9)
	}
}

func TestReachStaysOnItsPathBetweenKeys(t *testing.T) {
	hips, err := bone(t, "hips", vector3.New(0., 2., 0.), vector3.New(0., 2., 1.)).AddTrack(rig.Track{
		Clip:         step,
		Translations: keys(1, vector3.Zero[float64](), vector3.New(0., -0.6, 0.)),
		Rotations:    keys(1, quaternion.Identity(), quaternion.FromTheta(0.3, vector3.Up[float64]())),
	})
	require.NoError(t, err)
	for name, path := range map[string]animation.Frames[vector3.Float64]{
		"planted": keys(1, vector3.New(0.2, 0.2, 0.)),
		"moving":  keys(1, vector3.New(0.2, 0.3, -0.5), vector3.New(0.2, 0.3, 0.5)),
	} {
		t.Run(name, func(t *testing.T) {
			reached, err := motion.Reach{End: named("foot.0"), Positions: path}.Apply(leg(t, hips), step)
			require.NoError(t, err)
			for i := range 101 {
				time := float64(i) / 100
				assertNear(t, path.At(time, vector3.Lerp[float64]), pose(t, reached, time)["foot.0"].Position(), 1e-3)
			}
		})
	}
}

func TestReachUnderAScaledBody(t *testing.T) {
	target := vector3.New(0.2, 0.4, 0.5)
	scaled := func(scale vector3.Float64) (rig.Joint, error) {
		hips, err := bone(t, "hips", vector3.New(0., 2., 0.)).AddTrack(rig.Track{Clip: step, Scales: keys(1, vector3.One[float64](), scale)})
		require.NoError(t, err)
		return motion.Reach{End: named("foot.0"), Positions: keys(1, target)}.Apply(leg(t, hips), step)
	}

	reached, err := scaled(vector3.Fill(1.2))
	require.NoError(t, err)
	assertNear(t, target, pose(t, reached, 1)["foot.0"].Position(), 1e-9)

	_, err = scaled(vector3.New(1.1, 0.8, 1.1))
	assert.ErrorContains(t, err, `joint "thigh.0" is scaled unevenly`)
}

func TestReachDoesNotTwistTheLimb(t *testing.T) {
	skeleton := leg(t, bone(t, "hips", vector3.New(0., 2., 0.)))
	target := vector3.New(0.9, 0.6, 0.5)
	reached, err := motion.Reach{End: named("foot.0"), Positions: keys(1, target)}.Apply(skeleton, step)
	require.NoError(t, err)

	rest, at := pose(t, skeleton, 0), pose(t, reached, 0)
	hinge := target.Sub(at["thigh.0"].Position()).Cross(vector3.Forward[float64]()).Normalized()
	restHinge := vector3.Down[float64]().Cross(vector3.Forward[float64]())
	for _, name := range []string{"thigh.0", "shin.0"} {
		turn := at[name].Rotation().Multiply(rest[name].Rotation().Conjugate())
		assertNear(t, hinge, turn.Rotate(restHinge), 1e-9)
	}
}

func TestReachBeyondTheLimbStraightensIt(t *testing.T) {
	skeleton := leg(t, bone(t, "hips", vector3.New(0., 2., 0.)))
	reached, err := motion.Reach{End: named("foot.0"), Positions: keys(1, vector3.New(0.2, -5., 0.))}.Apply(skeleton, step)
	require.NoError(t, err)

	at := pose(t, reached, 0)
	length := math.Hypot(1, 0.3) + math.Hypot(0.8, 0.3)
	assertNear(t, vector3.New(0.2, 2-length, 0.), at["foot.0"].Position(), 1e-6)
}

func TestReachBendsAStraightLimb(t *testing.T) {
	arm := bone(t, "arm", vector3.New(0., 0., 0.), vector3.New(1., 0., 0.), vector3.New(2., 0., 0.))
	reach := motion.Reach{End: named("arm.2"), Positions: keys(1, vector3.New(1., 0., 0.))}

	_, err := reach.Apply(arm, step)
	assert.EqualError(t, err, `the limb ending at "arm.2" is straight at rest and needs a bend direction`)

	reach.Bend = vector3.Down[float64]()
	reached, err := reach.Apply(arm, step)
	require.NoError(t, err)
	assertNear(t, vector3.New(0.5, -math.Sqrt(0.75), 0.), pose(t, reached, 0)["arm.1"].Position(), 1e-9)

	reach.Bend = vector3.Right[float64]()
	_, err = reach.Apply(arm, step)
	assert.EqualError(t, err, `the bend direction runs along the limb ending at "arm.2"`)
}

func TestReachErrors(t *testing.T) {
	skeleton := leg(t, bone(t, "hips", vector3.New(0.2, 2., 0.)))
	target := keys(1, vector3.New(0.2, 0.3, 0.))

	_, err := motion.Reach{End: named("paw"), Positions: target}.Apply(skeleton, step)
	assert.EqualError(t, err, `the skeleton has no joint named "paw"`)

	_, err = motion.Reach{End: named("shin.0"), Positions: target}.Apply(skeleton, step)
	assert.EqualError(t, err, `joint "shin.0" needs two bones above it`)

	_, err = motion.Reach{End: named("foot.0")}.Apply(skeleton, step)
	assert.ErrorContains(t, err, "positions: empty track")

	_, err = motion.Reach{End: named("foot.0"), Positions: keys(1, vector3.New(0.2, 2., 0.))}.Apply(skeleton, step)
	assert.EqualError(t, err, `reaching with "foot.0" at 0 seconds: target is on the anchor`)

	once, err := motion.Reach{End: named("foot.0"), Positions: target}.Apply(skeleton, step)
	require.NoError(t, err)
	_, err = motion.Reach{End: named("foot.0"), Positions: target}.Apply(once, step)
	assert.EqualError(t, err, `joint "shin.0" is already animated in clip "step"`)

	idled, err := motion.Reach{End: named("foot.0"), Positions: target}.Apply(once, rig.Clip{Name: "idle", Duration: 2})
	require.NoError(t, err)
	assert.Len(t, idled.Clips(), 2)
}
