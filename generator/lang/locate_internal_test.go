package lang

import (
	"testing"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/stretchr/testify/assert"
)

func TestLoadErrorsAreLocatedHoweverTheyNameTheNode(t *testing.T) {
	result := Result{Positions: map[string]syntax.Position{
		"mat":         {Line: 2, Column: 1},
		"pick":        {Line: 5, Column: 1},
		"Anon-Node-3": {Line: 7, Column: 9},
	}}
	tests := map[string]string{
		`node mat literal "Alpha Mode": "Bogus" is not an AlphaMode`:     " (mat is at 2:1)",
		`node mat: no such type`:                                         " (mat is at 2:1)",
		`node pick's "B" input reads node mat, which does not exist`:     " (pick is at 5:1, mat is at 2:1)",
		`node Anon-Node-3 reads its own output`:                          " (Anon-Node-3 is at 7:9)",
		`node "mat"'s "Out" output is int, but node "pick"'s "B" is not`: " (mat is at 2:1, pick is at 5:1)",
		`node other literal "X": no position is known for it`:            "",
	}
	for message, located := range tests {
		t.Run(message, func(t *testing.T) {
			assert.Equal(t, message+located, result.locate(message))
		})
	}
}
