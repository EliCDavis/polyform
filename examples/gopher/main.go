package main

import (
	"image/color"
	"log"
	"math"
	"time"

	"github.com/EliCDavis/polyform/formats/gltf"
	"github.com/EliCDavis/polyform/math/geometry"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/modeling/animation"
	"github.com/EliCDavis/polyform/modeling/marching"
	"github.com/EliCDavis/polyform/modeling/meshops"
	"github.com/EliCDavis/polyform/modeling/motion"
	"github.com/EliCDavis/polyform/modeling/rig"
	"github.com/EliCDavis/vector/vector3"
)

func main() {
	start := time.Now()

	// Colors
	gopherBlue := color.RGBA{R: 90, G: 218, B: 255, A: 255}
	gopherYellow := color.RGBA{R: 243, G: 245, B: 211, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}

	buttPosition := vector3.New(0., 0., 0.)
	hipPosition := vector3.New(0., 0.3, 0.1)
	headPosition := vector3.New(0., 1., 0.)

	armStart := vector3.New(0.7, 0.4, 0.45)
	hand := vector3.New(.9, 0.6, 0.6)

	legStart := vector3.New(.525, -0.5, 0.)
	footPos := vector3.New(.7, -0.6, 0.4)

	bodyRadius := .8
	gopherBody := marching.MultiSegmentLine(
		[]vector3.Float64{
			buttPosition,
			hipPosition,
			headPosition,
		},
		bodyRadius,
		1,
	).WithColor(gopherBlue)

	eyeWidth := 0.4
	gopherEye := marching.Sphere(vector3.New(eyeWidth, 1, 0.6), 0.4, 1).WithColor(white)
	gopherPupil := marching.Sphere(vector3.New(eyeWidth+.1, 1, .85), 0.2, 2).WithColor(black)

	armRadius := 0.1
	gopherArm := marching.Line(armStart, hand, armRadius, 1).WithColor(gopherYellow)
	gopherLeg := marching.Line(legStart, footPos, armRadius, 1).WithColor(gopherYellow)

	tailStart := vector3.New(0., -0.25, -.4)
	tailEnd := vector3.New(0., -0.4, -.8)
	tailRadius := 0.15
	gopherTail := marching.Line(tailStart, tailEnd, tailRadius, 1).WithColor(gopherBlue)

	gopherEar := marching.Line(
		vector3.New(.3, 0.5, .2),
		vector3.New(.6, 1.7, 0.),
		0.2,
		1,
	).WithColor(gopherBlue)

	gopherNose := marching.Sphere(
		vector3.New(0., 0.6, .9),
		0.15,
		2,
	).WithColor(color.RGBA{0, 0, 0, 255})

	gopherJowel := marching.Sphere(
		vector3.New(.10, 0.5, 1.),
		0.15,
		2,
	).WithColor(gopherYellow)

	gopherTooth := marching.Box(
		vector3.New(.0, 0.35, .9),
		vector3.Fill(0.2),
		1,
	).WithColor(color.RGBA{255, 255, 255, 255})

	gopher := marching.MirrorAxis(marching.CombineFields(
		gopherBody,
		gopherEye,
		gopherPupil,
		gopherArm,
		gopherLeg,
		gopherTail,
		gopherEar,
		gopherNose,
		gopherJowel,
		gopherTooth,
	), marching.XAxis)

	mesh := gopher.March(modeling.PositionAttribute, 40, 0.).
		Transform(
			meshops.LaplacianSmoothTransformer{
				Attribute:       modeling.PositionAttribute,
				Iterations:      20,
				SmoothingFactor: .1,
			},
			meshops.SmoothNormalsTransformer{},
		)

	log.Printf("time to mesh: %s", time.Since(start))

	wag := rig.Clip{Name: "wag", Duration: 0.5}
	wagAngles := make([]float64, 24)
	for i := range wagAngles {
		wagAngles[i] = 0.6 * math.Sin(2*math.Pi*float64(i)/float64(len(wagAngles)-1))
	}

	tail := check(motion.Bend{Angle: animation.Curve(animation.UniformFrames(wagAngles, wag.Duration)), Axis: vector3.Up[float64]()}.Apply(chain("tail", tailStart, tailEnd), wag))
	arm := chain("arm.L", armStart, hand)
	leg := chain("leg.L", legStart, footPos)

	skeleton := check(chain("spine", buttPosition, hipPosition, headPosition).Attach(
		tail,
		arm,
		check(arm.Mirror(vector3.Right[float64](), ".L", ".R")),
		leg,
		check(leg.Mirror(vector3.Right[float64](), ".L", ".R")),
	))

	mesh = check(rig.VoxelBinder{
		VoxelSize:     0.05,
		Stiffness:     0.2,
		Inside:        gopher.Float1Functions[modeling.PositionAttribute],
		MaxInfluences: rig.MaxInfluences,
	}.Bind(mesh, skeleton))
	mesh = check(check(rig.ReadSkin(mesh)).Smooth(mesh, 4, 0.5)).Write(mesh, rig.MaxInfluences)

	log.Printf("time to rig: %s", time.Since(start))

	err := gltf.SaveBinary("tmp/gopher/gopher.glb", gltf.PolyformScene{
		Models: []*gltf.PolyformModel{
			{
				Name:     "Gopher",
				Mesh:     &mesh,
				Skeleton: &skeleton,
			},
		},
	}, nil)
	if err != nil {
		panic(err)
	}
}

func chain(name string, points ...vector3.Float64) rig.Joint {
	return check(rig.Chain(name, geometry.FrameTRSs(geometry.PathFrames(points, false))))
}

func check[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}
