package syntax

import "strings"

var (
	Keywords  = []string{"graph", "enum", "import", "foreach", "each", "true", "false", "pi", "none"}
	Functions = []string{"min", "max", "round", "floor", "ceil", "clamp", "abs", "sqrt", "length", "normalize", "dot", "distance"}
)

type File struct {
	Header       map[string]string
	Imports      []Import
	Declarations []Declaration
}

type Import struct {
	Position Position
	Path     string
}

type Declaration interface {
	declaration()
}

type Statement interface {
	statement()
}

type Binding struct {
	Position    Position
	Name        string
	Description string
	Embed       string
	Value       Expression
}

type Assign struct {
	Position Position
	Name     string
	Value    Expression
}

type Graph struct {
	Position    Position
	Name        string
	Description string
	Parameters  []Parameter
	Results     []Parameter
	Body        []Statement
}

type Parameter struct {
	Position Position
	Name     string
	Type     Type
	Each     bool
	Default  Expression
}

type Enum struct {
	Position    Position
	Name        string
	Description string
	Members     []string
}

type Type struct {
	Position  Position
	Lists     int
	Name      string
	Arguments []Type
}

func (t Type) String() string {
	var b strings.Builder
	b.WriteString(strings.Repeat("[]", t.Lists))
	b.WriteString(t.Name)
	if len(t.Arguments) > 0 {
		b.WriteByte('[')
		for i, a := range t.Arguments {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(a.String())
		}
		b.WriteByte(']')
	}
	return b.String()
}

func (*Binding) declaration() {}
func (*Graph) declaration()   {}
func (*Enum) declaration()    {}

func (*Binding) statement() {}
func (*Assign) statement()  {}

type Expression interface {
	Start() Position
}

type Identifier struct {
	Position Position
	Name     string
}

type Selector struct {
	Position Position
	Target   Expression
	Field    string
}

type Call struct {
	Position      Position
	Function      Expression
	TypeArguments []Type
	Arguments     []Argument
	ForEach       bool
}

type Argument struct {
	Position Position
	Name     string
	Value    Expression
}

type FunctionCall struct {
	Position  Position
	Name      string
	Arguments []Expression
}

type IntLiteral struct {
	Position Position
	Value    int64
}

type FloatLiteral struct {
	Position Position
	Value    float64
}

type StringLiteral struct {
	Position Position
	Value    string
}

type BoolLiteral struct {
	Position Position
	Value    bool
}

// ColorLiteral holds the hex digits after '#', six or eight of them.
type ColorLiteral struct {
	Position Position
	Hex      string
}

type None struct {
	Position Position
}

type Tuple struct {
	Position Position
	Elements []Expression
}

type List struct {
	Position Position
	Elements []Expression
}

type Map struct {
	Position Position
	Entries  []MapEntry
}

type MapEntry struct {
	Position Position
	Key      string
	Value    Expression
}

type Index struct {
	Position Position
	List     Expression
	At       Expression
}

type Slice struct {
	Position Position
	List     Expression
	Low      Expression
	High     Expression
}

type Conditional struct {
	Position  Position
	Condition Expression
	Then      Expression
	Else      Expression
}

type Operator string

const (
	Add          Operator = "+"
	Subtract     Operator = "-"
	Multiply     Operator = "*"
	Divide       Operator = "/"
	Modulo       Operator = "%"
	Less         Operator = "<"
	LessEqual    Operator = "<="
	Greater      Operator = ">"
	GreaterEqual Operator = ">="
	Equal        Operator = "=="
	NotEqual     Operator = "!="
	And          Operator = "&&"
	Or           Operator = "||"
	Not          Operator = "!"
)

type Binary struct {
	Position Position
	Operator Operator
	Left     Expression
	Right    Expression
}

type Unary struct {
	Position Position
	Operator Operator
	Operand  Expression
}

func (e *Identifier) Start() Position    { return e.Position }
func (e *Selector) Start() Position      { return e.Position }
func (e *Call) Start() Position          { return e.Position }
func (e *FunctionCall) Start() Position  { return e.Position }
func (e *IntLiteral) Start() Position    { return e.Position }
func (e *FloatLiteral) Start() Position  { return e.Position }
func (e *StringLiteral) Start() Position { return e.Position }
func (e *BoolLiteral) Start() Position   { return e.Position }
func (e *ColorLiteral) Start() Position  { return e.Position }
func (e *None) Start() Position          { return e.Position }
func (e *Tuple) Start() Position         { return e.Position }
func (e *List) Start() Position          { return e.Position }
func (e *Map) Start() Position           { return e.Position }
func (e *Index) Start() Position         { return e.Position }
func (e *Slice) Start() Position         { return e.Position }
func (e *Conditional) Start() Position   { return e.Position }
func (e *Binary) Start() Position        { return e.Position }
func (e *Unary) Start() Position         { return e.Position }
