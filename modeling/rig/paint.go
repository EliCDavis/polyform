package rig

import (
	"fmt"
	"math"
	"slices"

	"github.com/EliCDavis/polyform/modeling"
	"github.com/EliCDavis/polyform/nodes"
)

// Paint blends the original weights with field coverage on each part's root.
// Overlapping fields share the available weight independently of input order.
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
			shares[k] = coverage(p.Field(pos.At(i)), fade)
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
			weight := share / math.Max(1, total)
			j := targets[k]
			idx := slices.IndexFunc(next, func(a Influence) bool { return a.Joint == j })
			if idx < 0 {
				next = append(next, Influence{j, weight})
			} else {
				next[idx].Weight += weight
			}
		}
		out.rows[i] = next
	}
	return out, nil
}

type PaintWeightsNode struct {
	Skin  nodes.Output[SkinWeights]
	Parts []nodes.Output[Part]  `description:"Each field paints the root joint of its SkinPart. Overlaps share weight."`
	Fade  nodes.Output[float64] `default:"0.0" description:"Smooth transition distance outside the fields."`
}

func (PaintWeightsNode) Description() string {
	return "Paint local joint weights over an editable skin, preserving weights outside the field falloffs."
}

func (n PaintWeightsNode) Out(out *nodes.StructOutput[SkinWeights]) {
	if n.Skin == nil {
		return
	}
	s, err := nodes.GetOutputValue(out, n.Skin).Paint(nodes.GetOutputValues(out, n.Parts), nodes.GetOutputValue(out, n.Fade))
	out.CaptureError(err)
	out.Set(s)
}
