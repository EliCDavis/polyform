package lower

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditorGrammarKnowsEveryReservedName(t *testing.T) {
	data, err := os.ReadFile("../../../editors/vscode/syntaxes/pf.tmLanguage.json")
	require.NoError(t, err)
	var grammar struct {
		Repository map[string]json.RawMessage `json:"repository"`
	}
	require.NoError(t, json.Unmarshal(data, &grammar))

	matches := func(rule string, name string) bool {
		var r struct {
			Match    string `json:"match"`
			Patterns []struct {
				Match string `json:"match"`
			} `json:"patterns"`
		}
		require.NoError(t, json.Unmarshal(grammar.Repository[rule], &r))
		all := []string{r.Match}
		for _, p := range r.Patterns {
			all = append(all, p.Match)
		}
		for _, m := range all {
			if m == "" {
				continue
			}
			re, err := regexp.Compile(regexp.MustCompile(`\(\?=.*\)$`).ReplaceAllString(m, ""))
			require.NoError(t, err, m)
			if re.FindString(name) == name {
				return true
			}
		}
		return false
	}

	for _, k := range syntax.Keywords {
		assert.True(t, matches("keywords", k), "grammar keywords miss %s", k)
	}
	for _, b := range append(sortedKeys(declarations), syntax.Functions...) {
		assert.True(t, matches("builtins", b), "grammar builtins miss %s", b)
	}
}
