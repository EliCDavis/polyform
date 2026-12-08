package syntax

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

const directivePrefix = "//pf:"

type bailout struct{}

type parser struct {
	tokens          []token
	index           int
	errors          Diagnostics
	seenDeclaration bool
	header          map[string]string
}

type leading struct {
	doc   []string
	embed *token
}

func Parse(source string) (*File, error) {
	return ParseFile("", source)
}

func ParseFile(name, source string) (*File, error) {
	tokens, errors := scan(name, source)
	p := &parser{tokens: tokens, errors: errors}
	file := p.parseFile()
	if len(p.errors) > 0 {
		return file, p.errors
	}
	return file, nil
}

func (p *parser) current() token {
	return p.tokens[p.index]
}

func (p *parser) at(kind tokenKind) bool {
	return p.tokens[p.index].kind == kind
}

func (p *parser) atKeyword(word string) bool {
	t := p.current()
	return t.kind == tokenIdentifier && t.text == word
}

func (p *parser) atNamedValue() bool {
	return p.at(tokenIdentifier) && p.tokens[p.index+1].kind == tokenColon
}

func (p *parser) next() token {
	t := p.tokens[p.index]
	if t.kind != tokenEndOfFile {
		p.index++
	}
	return t
}

func (p *parser) fail(pos Position, format string, args ...any) {
	p.errors.Add(pos, format, args...)
	panic(bailout{})
}

func (p *parser) expect(kind tokenKind, context string) token {
	t := p.current()
	if t.kind != kind {
		p.fail(t.position, "expected %s %s, found %s", kind, context, t.describe())
	}
	return p.next()
}

// skipSpace drops newlines and comments; only valid inside brackets.
func (p *parser) skipSpace() {
	for p.at(tokenNewline) || p.at(tokenComment) {
		p.next()
	}
}

func (p *parser) list(closer tokenKind, context string, item func()) {
	for {
		p.skipSpace()
		if p.at(closer) {
			p.next()
			return
		}
		item()
		p.skipSpace()
		if p.at(tokenComma) {
			p.next()
			continue
		}
		if !p.at(closer) {
			t := p.current()
			p.fail(t.position, "expected ',' or %s %s, found %s", closer, context, t.describe())
		}
	}
}

func (p *parser) leadingComments() (doc string, embed *token) {
	var l leading
	blank := true
	for {
		t := p.current()
		switch t.kind {
		case tokenNewline:
			if blank {
				if !p.seenDeclaration && p.header == nil && len(l.doc) > 0 {
					p.header = parseHeader(l.doc)
				}
				p.misplacedEmbed(l.embed)
				l = leading{}
			}
			blank = true
		case tokenComment:
			p.comment(&l, t)
			blank = false
		default:
			return strings.Join(l.doc, "\n"), l.embed
		}
		p.next()
	}
}

func parseHeader(lines []string) map[string]string {
	header := make(map[string]string)
	for _, line := range lines {
		key, value, ok := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			continue
		}
		header[key] = strings.TrimSpace(value)
	}
	return header
}

func (p *parser) comment(l *leading, t token) {
	directive, isDirective := strings.CutPrefix(t.text, directivePrefix)
	if !isDirective {
		l.doc = append(l.doc, strings.TrimPrefix(strings.TrimPrefix(t.text, "//"), " "))
		return
	}

	name, argument, _ := strings.Cut(directive, " ")
	argument = strings.TrimSpace(argument)
	switch {
	case name != "embed":
		p.errors.Add(t.position, "unknown directive //pf:%s", name)
	case argument == "":
		p.errors.Add(t.position, "//pf:embed needs a file path")
	case l.embed != nil:
		p.errors.Add(t.position, "only one //pf:embed per binding")
	default:
		embed := t
		embed.text = argument
		l.embed = &embed
	}
}

func (p *parser) endStatement() {
	if p.at(tokenComment) {
		p.next()
	}
	t := p.current()
	if t.kind == tokenNewline || t.kind == tokenEndOfFile || t.kind == tokenRightBrace {
		return
	}
	p.fail(t.position, "expected end of line, found %s", t.describe())
}

func (p *parser) skipToNextDeclaration() {
	for !p.at(tokenEndOfFile) {
		if p.next().kind != tokenNewline {
			continue
		}
		t := p.current()
		if t.position.Column == 1 && t.kind != tokenNewline && t.kind != tokenRightBrace && t.kind != tokenRightParen {
			return
		}
	}
}

func (p *parser) recovered(parse func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, bailed := r.(bailout); !bailed {
				panic(r)
			}
			ok = false
		}
	}()
	parse()
	return true
}

func (p *parser) parseFile() *File {
	file := &File{}
	for {
		doc, embed := p.leadingComments()
		if p.at(tokenEndOfFile) {
			p.misplacedEmbed(embed)
			break
		}
		if !p.recovered(func() { p.parseDeclaration(file, doc, embed) }) {
			p.skipToNextDeclaration()
		}
		p.seenDeclaration = true
	}
	file.Header = p.header
	return file
}

func (p *parser) parseDeclaration(file *File, doc string, embed *token) {
	t := p.current()
	switch {
	case p.atKeyword("import"):
		p.misplacedEmbed(embed)
		p.next()
		path := p.expect(tokenString, "after import")
		file.Imports = append(file.Imports, Import{Position: t.position, Path: path.text})
		p.endStatement()

	case p.atKeyword("graph"):
		p.misplacedEmbed(embed)
		file.Declarations = append(file.Declarations, p.parseGraph(doc))

	case p.atKeyword("enum"):
		p.misplacedEmbed(embed)
		file.Declarations = append(file.Declarations, p.parseEnum(doc))

	case t.kind == tokenIdentifier:
		binding, ok := p.parseStatement(doc, embed).(*Binding)
		if !ok {
			p.fail(t.position, "'=' assigns a graph result and only belongs inside a graph body; declare %s with ':='", t.text)
		}
		file.Declarations = append(file.Declarations, binding)

	default:
		p.misplacedEmbed(embed)
		p.fail(t.position, "expected a declaration, found %s", t.describe())
	}
}

func (p *parser) misplacedEmbed(embed *token) {
	if embed != nil {
		p.errors.Add(embed.position, "//pf:embed must sit directly above a binding")
	}
}

func (p *parser) parseStatement(doc string, embed *token) Statement {
	name := p.expect(tokenIdentifier, "to start a statement")
	switch p.current().kind {
	case tokenDefine:
		p.next()
		binding := &Binding{Position: name.position, Name: name.text, Description: doc, Value: p.parseExpression()}
		if embed != nil {
			binding.Embed = embed.text
		}
		p.endStatement()
		return binding
	case tokenAssign:
		p.misplacedEmbed(embed)
		p.next()
		assign := &Assign{Position: name.position, Name: name.text, Value: p.parseExpression()}
		p.endStatement()
		return assign
	}
	p.misplacedEmbed(embed)
	t := p.current()
	p.fail(t.position, "expected ':=' after %s, found %s", name.text, t.describe())
	return nil
}

func (p *parser) parseGraph(doc string) *Graph {
	start := p.next()
	name := p.expect(tokenIdentifier, "after graph")
	if slices.Contains(Functions, name.text) {
		p.errors.Add(name.position, "%s is a math function; pick another name for the graph", name.text)
	}
	g := &Graph{Position: start.position, Name: name.text, Description: doc}

	p.expect(tokenLeftParen, "to open "+name.text+"'s parameters")
	g.Parameters = p.parseParameters(name.text+"'s parameters", true)
	if p.at(tokenLeftParen) {
		p.next()
		g.Results = p.parseParameters(name.text+"'s results", false)
	}

	p.expect(tokenLeftBrace, "to open "+name.text+"'s body")
	for {
		doc, embed := p.leadingComments()
		if p.at(tokenRightBrace) {
			p.misplacedEmbed(embed)
			p.next()
			break
		}
		if p.at(tokenEndOfFile) {
			p.fail(p.current().position, "graph %s is not closed with '}'", name.text)
		}
		if p.atKeyword("graph") || p.atKeyword("enum") || p.atKeyword("import") {
			p.fail(p.current().position, "%s declarations belong at the top level, not inside graph %s", p.current().text, name.text)
		}
		g.Body = append(g.Body, p.parseStatement(doc, embed))
	}
	p.endStatement()
	return g
}

func (p *parser) parseParameters(context string, allowDefaults bool) []Parameter {
	var parameters []Parameter
	p.list(tokenRightParen, "in "+context, func() {
		name := p.expect(tokenIdentifier, "for a parameter name")
		parameter := Parameter{Position: name.position, Name: name.text}
		if p.atKeyword("each") {
			p.next()
			parameter.Each = true
		}
		parameter.Type = p.parseType()
		if parameter.Each && parameter.Type.Lists > 0 {
			p.errors.Add(parameter.Type.Position, "%s: 'each' takes the element type, not a list", name.text)
		}
		if p.at(tokenAssign) {
			equals := p.next()
			if !allowDefaults {
				p.fail(equals.position, "results have no default values")
			}
			parameter.Default = p.parseExpression()
		}
		parameters = append(parameters, parameter)
	})
	return parameters
}

func (p *parser) parseType() Type {
	t := Type{Position: p.current().position}
	for p.at(tokenLeftBracket) {
		p.next()
		p.expect(tokenRightBracket, "to finish '[]'")
		t.Lists++
	}
	t.Name = p.expect(tokenIdentifier, "for a type").text
	if p.at(tokenDot) {
		p.next()
		t.Name += "." + p.expect(tokenIdentifier, "after '.' in a type").text
	}
	if p.at(tokenLeftBracket) {
		t.Arguments = p.parseTypeArguments()
	}
	return t
}

func (p *parser) parseTypeArguments() []Type {
	p.expect(tokenLeftBracket, "to open type arguments")
	var arguments []Type
	p.list(tokenRightBracket, "in type arguments", func() {
		arguments = append(arguments, p.parseType())
	})
	if len(arguments) == 0 {
		p.fail(p.tokens[p.index-1].position, "empty type argument list")
	}
	return arguments
}

func (p *parser) parseEnum(doc string) *Enum {
	start := p.next()
	name := p.expect(tokenIdentifier, "after enum")
	e := &Enum{Position: start.position, Name: name.text, Description: doc}
	p.expect(tokenLeftBrace, "to open enum "+name.text)
	p.list(tokenRightBrace, "in enum "+name.text, func() {
		member := p.expect(tokenIdentifier, "for an enum member")
		if slices.Contains(e.Members, member.text) {
			p.errors.Add(member.position, "enum %s lists %s twice", name.text, member.text)
		}
		e.Members = append(e.Members, member.text)
	})
	if len(e.Members) == 0 {
		p.errors.Add(e.Position, "enum %s has no members", name.text)
	}
	p.endStatement()
	return e
}

func (p *parser) parseExpression() Expression {
	x := p.parseBinary(0)
	if !p.at(tokenQuestion) {
		return x
	}
	question := p.next()
	p.skipSpace()
	then := p.parseExpression()
	p.skipSpace()
	p.expect(tokenColon, "after the true branch of '?'")
	p.skipSpace()
	return &Conditional{Position: question.position, Condition: x, Then: then, Else: p.parseExpression()}
}

var precedence = [tokenCount]int{
	tokenOr:           1,
	tokenAnd:          2,
	tokenEqual:        3,
	tokenNotEqual:     3,
	tokenLess:         3,
	tokenLessEqual:    3,
	tokenGreater:      3,
	tokenGreaterEqual: 3,
	tokenPlus:         4,
	tokenMinus:        4,
	tokenStar:         5,
	tokenSlash:        5,
	tokenPercent:      5,
}

func (p *parser) parseBinary(minimum int) Expression {
	x := p.parseUnary()
	for {
		t := p.current()
		if precedence[t.kind] <= minimum {
			return x
		}
		p.next()
		p.skipSpace()
		x = &Binary{Position: t.position, Operator: Operator(t.text), Left: x, Right: p.parseBinary(precedence[t.kind])}
	}
}

func (p *parser) parseUnary() Expression {
	t := p.current()
	switch t.kind {
	case tokenNot:
		p.next()
		return &Unary{Position: t.position, Operator: Not, Operand: p.parseUnary()}
	case tokenMinus:
		p.next()
		x := p.parseUnary()
		switch literal := x.(type) {
		case *IntLiteral:
			literal.Position, literal.Value = t.position, -literal.Value
			return literal
		case *FloatLiteral:
			literal.Position, literal.Value = t.position, -literal.Value
			return literal
		}
		return &Unary{Position: t.position, Operator: Subtract, Operand: x}
	}
	return p.parsePostfix()
}

func (p *parser) parsePostfix() Expression {
	if p.atKeyword("foreach") {
		start := p.next()
		call, ok := p.parsePostfix().(*Call)
		if !ok {
			p.fail(start.position, "foreach must be followed by a subgraph call")
		}
		call.ForEach = true
		call.Position = start.position
		return call
	}

	x := p.parsePrimary()
	for {
		switch {
		case p.at(tokenDot):
			p.next()
			field := p.expect(tokenIdentifier, "after '.'")
			x = &Selector{Position: field.position, Target: x, Field: field.text}

		case p.at(tokenLeftBracket) && p.typeArgumentsAhead():
			typeArguments := p.parseTypeArguments()
			x = p.parseCall(x, typeArguments)

		case p.at(tokenLeftBracket):
			x = p.parseIndex(x)

		case p.at(tokenLeftParen):
			if name, ok := x.(*Identifier); ok && slices.Contains(Functions, name.Name) {
				open := p.next()
				x = &FunctionCall{Position: name.Position, Name: name.Name, Arguments: p.parseElements(tokenRightParen, name.Name+"(...) opened at "+open.position.String())}
				continue
			}
			x = p.parseCall(x, nil)

		default:
			return x
		}
	}
}

func (p *parser) parseIndex(list Expression) Expression {
	open := p.next()
	p.skipSpace()
	var low, high Expression
	if !p.at(tokenColon) {
		low = p.parseExpression()
		p.skipSpace()
	}
	if !p.at(tokenColon) {
		p.expect(tokenRightBracket, "to close the index")
		return &Index{Position: open.position, List: list, At: low}
	}
	p.next()
	p.skipSpace()
	if !p.at(tokenRightBracket) {
		high = p.parseExpression()
		p.skipSpace()
	}
	p.expect(tokenRightBracket, "to close the slice")
	return &Slice{Position: open.position, List: list, Low: low, High: high}
}

// Only type arguments are followed by '('; an index is not.
func (p *parser) typeArgumentsAhead() bool {
	depth := 0
	for i := p.index; i < len(p.tokens); i++ {
		switch p.tokens[i].kind {
		case tokenLeftBracket:
			depth++
		case tokenRightBracket:
			depth--
			if depth == 0 {
				return p.tokens[i+1].kind == tokenLeftParen
			}
		}
	}
	return false
}

func callStart(function Expression) Position {
	if selector, ok := function.(*Selector); ok {
		return callStart(selector.Target)
	}
	return function.Start()
}

func (p *parser) parseCall(function Expression, typeArguments []Type) *Call {
	open := p.next()
	call := &Call{Position: callStart(function), Function: function, TypeArguments: typeArguments}
	p.list(tokenRightParen, "in the call opened at "+open.position.String(), func() {
		name := p.current()
		if !p.atNamedValue() {
			p.fail(name.position, "arguments are named, as Port: value; found %s", name.describe())
		}
		p.next()
		p.next()
		if slices.ContainsFunc(call.Arguments, func(a Argument) bool { return a.Name == name.text }) {
			p.errors.Add(name.position, "argument %s is given twice", name.text)
		}
		p.skipSpace()
		call.Arguments = append(call.Arguments, Argument{Position: name.position, Name: name.text, Value: p.parseExpression()})
		p.skipSpace()
		if p.atNamedValue() {
			p.fail(p.current().position, "missing ',' before argument %s", p.current().text)
		}
	})
	return call
}

func (p *parser) parsePrimary() Expression {
	t := p.current()
	switch t.kind {
	case tokenIdentifier:
		p.next()
		switch t.text {
		case "pi":
			return &FloatLiteral{Position: t.position, Value: math.Pi}
		case "true", "false":
			return &BoolLiteral{Position: t.position, Value: t.text == "true"}
		case "none":
			return &None{Position: t.position}
		}
		return &Identifier{Position: t.position, Name: t.text}

	case tokenInt:
		p.next()
		v, err := strconv.ParseInt(t.text, 10, 64)
		if err != nil {
			p.fail(t.position, "integer %s is out of range", t.text)
		}
		return &IntLiteral{Position: t.position, Value: v}

	case tokenFloat:
		p.next()
		v, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			p.fail(t.position, "invalid number %s", t.text)
		}
		return &FloatLiteral{Position: t.position, Value: v}

	case tokenString:
		p.next()
		return &StringLiteral{Position: t.position, Value: t.text}

	case tokenColor:
		p.next()
		return &ColorLiteral{Position: t.position, Hex: t.text}

	case tokenLeftParen:
		p.next()
		elements := p.parseElements(tokenRightParen, "parentheses")
		switch len(elements) {
		case 0:
			p.fail(t.position, "empty parentheses")
		case 1:
			return elements[0]
		case 2, 3, 4:
			return &Tuple{Position: t.position, Elements: elements}
		}
		p.fail(t.position, "a tuple has 2 to 4 elements, found %d", len(elements))

	case tokenLeftBracket:
		p.next()
		return &List{Position: t.position, Elements: p.parseElements(tokenRightBracket, "array")}

	case tokenLeftBrace:
		return p.parseMap()
	}
	p.fail(t.position, "expected a value, found %s", t.describe())
	return nil
}

func (p *parser) parseElements(closer tokenKind, context string) []Expression {
	var elements []Expression
	p.list(closer, "in "+context, func() {
		elements = append(elements, p.parseExpression())
	})
	return elements
}

func (p *parser) parseMap() Expression {
	m := &Map{Position: p.next().position}
	p.list(tokenRightBrace, "in map", func() {
		key := p.expect(tokenIdentifier, "for a map key")
		p.expect(tokenColon, "after map key "+key.text)
		if slices.ContainsFunc(m.Entries, func(e MapEntry) bool { return e.Key == key.text }) {
			p.errors.Add(key.position, "map key %s is given twice", key.text)
		}
		p.skipSpace()
		m.Entries = append(m.Entries, MapEntry{Position: key.position, Key: key.text, Value: p.parseExpression()})
	})
	return m
}
