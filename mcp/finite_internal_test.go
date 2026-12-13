package mcp

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFiniteJSONZeroesNaNsAndNamesTheirPaths(t *testing.T) {
	out := DescribeManifestOutput{
		Models: []ManifestModelSummary{{Path: "Gate", WorldRotation: &[4]float64{0, math.NaN(), 0, 1}}},
		Materials: []ManifestMaterialSummary{{
			Extensions: map[string]map[string]any{"KHR_materials_volume": {"thicknessFactor": math.Inf(1)}},
		}},
	}

	paths := finiteJSON(&out)

	assert.ElementsMatch(t, []string{"models[0].worldRotation[1]", "materials[0].extensions.KHR_materials_volume.thicknessFactor"}, paths)
	_, err := json.Marshal(out)
	require.NoError(t, err)
}
