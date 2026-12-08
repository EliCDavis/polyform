package schema

import "encoding/json"

type NodeTypeOutput struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Dynamic     bool   `json:"dynamic,omitempty"`
	Lifts       bool   `json:"lifts,omitempty"`
}

type NodeTypeInput struct {
	Type        string `json:"type"`
	IsArray     bool   `json:"isArray"`
	Description string `json:"description,omitempty"`
	Dynamic     bool   `json:"dynamic,omitempty"`
	Advanced    bool   `json:"advanced,omitempty"`

	// Lifted port stuff
	AcceptedTypes []string `json:"acceptedTypes,omitempty"`

	Literal bool            `json:"literal,omitempty"`
	Default json.RawMessage `json:"default,omitempty"`
}

type NodeType struct {
	DisplayName string                    `json:"displayName"`
	Info        string                    `json:"info"`
	Keywords    []string                  `json:"keywords,omitempty"`
	Type        string                    `json:"type"`
	Path        string                    `json:"path"`
	Outputs     map[string]NodeTypeOutput `json:"outputs,omitempty"`
	Inputs      map[string]NodeTypeInput  `json:"inputs,omitempty"`
	Parameter   Parameter                 `json:"parameter,omitempty"`
}
