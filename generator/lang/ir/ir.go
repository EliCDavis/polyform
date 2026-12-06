package ir

import (
	"encoding/json"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

type Program struct {
	Name        string
	Description string
	Version     string
	Root        Graph
	Graphs      []Graph
	Enums       []Enum
	Variables   []Variable
	Profiles    []Profile
	VariantSets []VariantSet
	Producers   []Producer
}

type Graph struct {
	Name        string
	Description string
	Nodes       []*Node
}

type Kind int

const (
	Call Kind = iota
	GraphCall
	EnumMembers
	Constant
	EnumConstant
	VariableRead
	Parameter
	Result
)

type Ref struct {
	Node string
	Port string
}

type Node struct {
	ID       string
	Position syntax.Position
	Kind     Kind
	Inputs   map[string]Ref
	Literals map[string]json.RawMessage

	// NodeType is the registered type a Call runs or a Constant is held in.
	NodeType string
	Graph    string
	Each     bool
	Enum     string
	Variable string

	Name        string
	Description string
	Value       json.RawMessage
	PortType    string
	Embed       []byte
}

func (n *Node) Connect(port string, from Ref) {
	if n.Inputs == nil {
		n.Inputs = make(map[string]Ref)
	}
	n.Inputs[port] = from
}

func (n *Node) SetLiteral(port string, value json.RawMessage) {
	if n.Literals == nil {
		n.Literals = make(map[string]json.RawMessage)
	}
	n.Literals[port] = value
}

type Enum struct {
	Name        string
	Description string
	Members     []string
}

type Variable struct {
	Path        string
	Description string
	Type        string
	Value       json.RawMessage
}

type Profile struct {
	Name   string
	Values map[string]json.RawMessage
}

type VariantSet struct {
	Name       string
	Dimensions []Dimension
}

type Dimension struct {
	Variable string
	Kind     string
	Min      json.RawMessage
	Max      json.RawMessage
	Samples  json.RawMessage
	Values   json.RawMessage
}

type Producer struct {
	Name string
	Node string
	Port string
}
