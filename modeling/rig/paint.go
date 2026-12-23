package rig

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/math/sdf"
	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
)

func (s SkinWeights) Paint(parts []Part, fade float64) (SkinWeights, error) {
	if fade < 0 || math.IsNaN(fade) || math.IsInf(fade, 0) {
		return s, fmt.Errorf("paint fade must be finite and nonnegative")
	}
	_, names, err := s.groups(nil)
	if err != nil {
		return s, err
	}
	targets := make([]int, len(parts))
	for i, p := range parts {
		j, ok := names[p.Chain.Name]
		if !ok || p.Field == nil {
			return s, fmt.Errorf("paint part %d needs a field and a known root joint, got %q", i, p.Chain.Name)
		}
		targets[i] = j
	}
	pos := s.mesh.Float3Attribute(modeling.PositionAttribute)
	out := s
	out.rows = slices.Clone(s.rows)
	shares := make([]float64, len(parts))
	for i, row := range s.rows {
		total := 0.
		for k, p := range parts {
			shares[k] = sdf.Falloff(p.Field, fade)(pos.At(i))
			total += shares[k]
		}
		if total == 0 {
			continue
		}
		if math.IsNaN(total) {
			return s, fmt.Errorf("invalid paint coverage at vertex %d", i)
		}
		next := make([]Influence, 0, len(row)+len(parts))
		if total < 1 {
			for _, a := range row {
				next = append(next, Influence{a.Joint, a.Weight * (1 - total)})
			}
		}
		for k, share := range shares {
			if share == 0 {
				continue
			}
			next = addInfluence(next, targets[k], share/math.Max(1, total))
		}
		out.rows[i] = next
	}
	return out, nil
}

type PaintWeightsNode struct {
	Skin  nodes.Output[SkinWeights]
	Parts []nodes.Output[Part]  `description:"Each field paints the first joint of its chain."`
	Fade  nodes.Output[float64] `default:"0.0" description:"Distance outside the fields over which the paint fades."`
}

func (PaintWeightsNode) Description() string {
	return "Gives the vertices inside each field to a joint, sharing overlaps evenly."
}

func (n PaintWeightsNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Skin == nil {
		return
	}
	s, err := nodes.GetOutputValue(out, n.Skin).Paint(nodes.GetOutputValues(out, n.Parts), nodes.GetOutputValue(out, n.Fade))
	out.CaptureError(err)
	out.Set(s)
}
