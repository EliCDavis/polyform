package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"

	"github.com/EliCDavis/polyform/generator"
	"github.com/EliCDavis/polyform/generator/variable/variabletypes"

	// Import these so they register their nodes with the generator
	"github.com/EliCDavis/polyform/drawing/coloring"
	_ "github.com/EliCDavis/polyform/drawing/coloring"
	"github.com/EliCDavis/polyform/drawing/texturing"
	_ "github.com/EliCDavis/polyform/drawing/texturing"
	_ "github.com/EliCDavis/polyform/drawing/texturing/normals"
	_ "github.com/EliCDavis/polyform/drawing/texturing/pattern"

	_ "github.com/EliCDavis/polyform/formats/colmap"
	"github.com/EliCDavis/polyform/formats/gltf"
	_ "github.com/EliCDavis/polyform/formats/obj"
	_ "github.com/EliCDavis/polyform/formats/opensfm"
	_ "github.com/EliCDavis/polyform/formats/ply"
	_ "github.com/EliCDavis/polyform/formats/splat"
	_ "github.com/EliCDavis/polyform/formats/spz"
	_ "github.com/EliCDavis/polyform/formats/stl"

	_ "github.com/EliCDavis/polyform/generator/enum"
	"github.com/EliCDavis/polyform/generator/manifest"
	"github.com/EliCDavis/polyform/generator/manifest/basics"
	_ "github.com/EliCDavis/polyform/generator/manifest/basics"
	_ "github.com/EliCDavis/polyform/generator/parameter"
	"github.com/EliCDavis/polyform/generator/persistence"
	"github.com/EliCDavis/polyform/generator/serialize"
	_ "github.com/EliCDavis/polyform/generator/subgraph"

	_ "github.com/EliCDavis/polyform/debug"

	_ "github.com/EliCDavis/polyform/math"
	_ "github.com/EliCDavis/polyform/math/constant"
	_ "github.com/EliCDavis/polyform/math/geometry"
	_ "github.com/EliCDavis/polyform/math/geometry/aabb"
	_ "github.com/EliCDavis/polyform/math/noise"
	_ "github.com/EliCDavis/polyform/math/quaternion"
	_ "github.com/EliCDavis/polyform/math/sdf"
	_ "github.com/EliCDavis/polyform/math/chance"
	_ "github.com/EliCDavis/polyform/math/sequence"
	_ "github.com/EliCDavis/polyform/math/trig"
	_ "github.com/EliCDavis/polyform/math/trs"
	_ "github.com/EliCDavis/polyform/math/unit"
	_ "github.com/EliCDavis/polyform/math/vector2"
	_ "github.com/EliCDavis/polyform/math/vector3"
	_ "github.com/EliCDavis/polyform/math/vector4"

	_ "github.com/EliCDavis/polyform/modeling"
	_ "github.com/EliCDavis/polyform/modeling/animation"
	_ "github.com/EliCDavis/polyform/modeling/csg"
	_ "github.com/EliCDavis/polyform/modeling/extrude"
	_ "github.com/EliCDavis/polyform/modeling/marching"
	_ "github.com/EliCDavis/polyform/modeling/meshops"
	_ "github.com/EliCDavis/polyform/modeling/rig"
	_ "github.com/EliCDavis/polyform/modeling/rig/animation"
	_ "github.com/EliCDavis/polyform/modeling/meshops/gausops"
	_ "github.com/EliCDavis/polyform/modeling/primitives"
	_ "github.com/EliCDavis/polyform/modeling/repeat"
	_ "github.com/EliCDavis/polyform/modeling/sketch"
	_ "github.com/EliCDavis/polyform/modeling/triangulation"
	_ "github.com/EliCDavis/polyform/modeling/voxelize"

	_ "github.com/EliCDavis/polyform/nodes/arrays"
	_ "github.com/EliCDavis/polyform/nodes/experimental"
	_ "github.com/EliCDavis/polyform/nodes/logic"
	_ "github.com/EliCDavis/polyform/nodes/opearations"
	_ "github.com/EliCDavis/polyform/nodes/text"
)

func textureEntry[T any](tex texturing.Texture[T], conversion func(T) color.Color) manifest.Entry {
	if tex.Width() == 0 || tex.Height() == 0 {
		return manifest.Entry{}
	}
	return manifest.Entry{Artifact: texturing.Artifact[T]{Texture: tex, Conversion: conversion}}
}

func main() {
	nodeSerializer := &serialize.TypeSwitch[manifest.Entry]{}
	gltf.RegisterOutputSerializers(nodeSerializer)

	serialize.Register(nodeSerializer, func(i image.Image) manifest.Entry {
		if i == nil || i.Bounds().Empty() {
			return manifest.Entry{}
		}
		return manifest.Entry{Artifact: basics.Image{Image: i}}
	})

	serialize.Register(nodeSerializer, func(tex texturing.Texture[float64]) manifest.Entry {
		return textureEntry(tex, func(v float64) color.Color {
			b := byte(math.Min(math.Max(v, 0), 1) * 255)
			return color.RGBA{R: b, G: b, B: b, A: 255}
		})
	})

	serialize.Register(nodeSerializer, func(tex texturing.Texture[bool]) manifest.Entry {
		return textureEntry(tex, func(b bool) color.Color {
			var v byte = 0
			if b {
				v = 255
			}
			return color.RGBA{R: v, G: v, B: v, A: 255}
		})
	})

	serialize.Register(nodeSerializer, func(tex texturing.Texture[color.Color]) manifest.Entry {
		return textureEntry(tex, func(b color.Color) color.Color {
			if b == nil {
				return color.RGBA{R: 0, G: 0, B: 0, A: 255}
			}
			return b
		})
	})

	serialize.Register(nodeSerializer, func(g coloring.Gradient[float64]) manifest.Entry {
		width := 100
		height := 20
		i := image.NewGray(image.Rect(0, 0, width, height))
		for x := range width {
			v := uint8(g.Sample(float64(x)/100.) * 255.)
			for y := range height {
				i.SetGray(x, y, color.Gray{Y: v})
			}
		}
		return manifest.Entry{Artifact: basics.Image{Image: i}}
	})

	serialize.Register(nodeSerializer, func(g coloring.Gradient[coloring.Color]) manifest.Entry {
		width := 100
		height := 20
		i := image.NewRGBA(image.Rect(0, 0, width, height))
		for x := range width {
			v := g.Sample(float64(x) / 100.)
			for y := range height {
				i.Set(x, y, v)
			}
		}
		return manifest.Entry{Artifact: basics.Image{Image: i}}
	})

	app := generator.App{
		Name:        "Polyform",
		Description: "Immutable mesh processing pipelines",
		Authors: []persistence.Author{
			{
				Name: "Eli C Davis",
				ContactInfo: []persistence.AuthorContact{
					{Medium: "bsky.app", Value: "@elicdavis.bsky.social"},
					{Medium: "github.com", Value: "EliCDavis"},
				},
			},
		},
		NodeOutputSerialization: nodeSerializer,
		Casts:                   casts(),
		VariableFactory:         variabletypes.New,

		Out: os.Stdout,
		Err: os.Stderr,
	}

	if err := app.Run(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
