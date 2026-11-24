package syntax

import "strconv"

type tokenKind uint8

// Punctuation that starts with another's text comes first: the scanner takes the first match.
const (
	tokenEndOfFile tokenKind = iota
	tokenNewline
	tokenComment
	tokenIdentifier
	tokenInt
	tokenFloat
	tokenString
	tokenColor

	tokenDefine
	tokenLessEqual
	tokenGreaterEqual
	tokenEqual
	tokenNotEqual
	tokenAnd
	tokenOr
	tokenAssign
	tokenColon
	tokenComma
	tokenDot
	tokenLeftParen
	tokenRightParen
	tokenLeftBracket
	tokenRightBracket
	tokenLeftBrace
	tokenRightBrace
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
	tokenPercent
	tokenLess
	tokenGreater
	tokenNot
	tokenQuestion

	tokenCount
)

var tokenNames = [tokenCount]string{
	tokenEndOfFile:  "end of file",
	tokenNewline:    "newline",
	tokenComment:    "comment",
	tokenIdentifier: "name",
	tokenInt:        "integer",
	tokenFloat:      "number",
	tokenString:     "string",
	tokenColor:      "color",
}

var punctuation = [tokenCount]string{
	tokenDefine:       ":=",
	tokenLessEqual:    "<=",
	tokenGreaterEqual: ">=",
	tokenEqual:        "==",
	tokenNotEqual:     "!=",
	tokenAnd:          "&&",
	tokenOr:           "||",
	tokenAssign:       "=",
	tokenColon:        ":",
	tokenComma:        ",",
	tokenDot:          ".",
	tokenLeftParen:    "(",
	tokenRightParen:   ")",
	tokenLeftBracket:  "[",
	tokenRightBracket: "]",
	tokenLeftBrace:    "{",
	tokenRightBrace:   "}",
	tokenPlus:         "+",
	tokenMinus:        "-",
	tokenStar:         "*",
	tokenSlash:        "/",
	tokenPercent:      "%",
	tokenLess:         "<",
	tokenGreater:      ">",
	tokenNot:          "!",
	tokenQuestion:     "?",
}

func (k tokenKind) String() string {
	if k < tokenDefine {
		return tokenNames[k]
	}
	return "'" + punctuation[k] + "'"
}

type token struct {
	kind     tokenKind
	position Position
	text     string
}

func (t token) describe() string {
	switch t.kind {
	case tokenIdentifier, tokenInt, tokenFloat:
		return "'" + t.text + "'"
	case tokenColor:
		return "'#" + t.text + "'"
	case tokenString:
		return "string " + strconv.Quote(t.text)
	}
	return t.kind.String()
}
