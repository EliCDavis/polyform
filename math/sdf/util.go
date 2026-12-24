package sdf

import (
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/sample"
	"github.com/EliCDavis/polyform/nodes"
	"github.com/EliCDavis/vector/vector3"
)

func presentFields(recorder nodes.ExecutionRecorder, ports []nodes.Output[sample.Vec3ToFloat]) []sample.Vec3ToFloat {
	return slices.DeleteFunc(nodes.GetOutputValues(recorder, ports), func(f sample.Vec3ToFloat) bool {
		return f == nil
	})
}

func presentColoredFields(recorder nodes.ExecutionRecorder, ports []nodes.Output[ColoredField]) []ColoredField {
	return slices.DeleteFunc(nodes.GetOutputValues(recorder, ports), func(f ColoredField) bool {
		return f.Distance == nil
	})
}

// Field meant to represent "nothing".
func nullField(f vector3.Float64) float64 {
	return math.Inf(1)
}
