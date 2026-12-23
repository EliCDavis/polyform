package animation

import (
	"fmt"
	"sort"
)

// Drive composes two piecewise linear curves exactly. The result changes
// slope at input keys and wherever a segment crosses a response key.
// Only the input domain represents time. The response domain is a value.
func Drive(input, response Curve) (Curve, error) {
	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("input: %w", err)
	}
	if err := response.Validate(); err != nil {
		return nil, fmt.Errorf("response: %w", err)
	}
	out := make(Curve, 0, len(input))
	for i, a := range input {
		out = append(out, NewFrame(a.time, response.At(a.val)))
		if i+1 == len(input) {
			break
		}
		b := input[i+1]
		if a.val == b.val {
			continue
		}
		low, high := min(a.val, b.val), max(a.val, b.val)
		first := sort.Search(len(response), func(j int) bool { return response[j].time > low })
		end := sort.Search(len(response), func(j int) bool { return response[j].time >= high })
		for j := first; j < end; j++ {
			k := j
			if a.val > b.val {
				k = end - 1 - (j - first)
			}
			key := response[k]
			t := Linear(a.time, b.time, (key.time-a.val)/(b.val-a.val))
			if t > out[len(out)-1].time && t < b.time {
				out = append(out, NewFrame(t, key.val))
			}
		}
	}
	return out, nil
}
