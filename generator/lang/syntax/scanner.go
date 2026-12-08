package syntax

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type scanner struct {
	file   string
	source string
	offset int
	line   int
	column int
	tokens []token
	errors Diagnostics
}

func scan(file, source string) ([]token, Diagnostics) {
	s := &scanner{file: file, source: source, line: 1, column: 1, tokens: make([]token, 0, len(source)/3+1)}
	for s.offset < len(s.source) {
		s.next()
	}
	s.emit(tokenEndOfFile, s.position(), "")
	return s.tokens, s.errors
}

func (s *scanner) position() Position {
	return Position{File: s.file, Line: s.line, Column: s.column}
}

func (s *scanner) peek(ahead int) byte {
	if s.offset+ahead >= len(s.source) {
		return 0
	}
	return s.source[s.offset+ahead]
}

func (s *scanner) emit(kind tokenKind, start Position, text string) {
	s.tokens = append(s.tokens, token{kind: kind, position: start, text: text})
}

// take consumes n bytes that hold no newline.
func (s *scanner) take(n int) string {
	text := s.source[s.offset : s.offset+n]
	s.offset += n
	s.column += utf8.RuneCountInString(text)
	return text
}

func (s *scanner) takeWhile(keep func(rune) bool) string {
	n := 0
	for s.offset+n < len(s.source) {
		r, size := utf8.DecodeRuneInString(s.source[s.offset+n:])
		if !keep(r) {
			break
		}
		n += size
	}
	return s.take(n)
}

func isDigit(r rune) bool      { return r >= '0' && r <= '9' }
func isNamePart(r rune) bool   { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
func isColorPart(r rune) bool  { return unicode.IsLetter(r) || unicode.IsDigit(r) }
func isHex(r rune) bool        { return isDigit(r) || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' }
func isNotNewline(r rune) bool { return r != '\n' }

func (s *scanner) next() {
	start := s.position()
	r, size := utf8.DecodeRuneInString(s.source[s.offset:])

	switch {
	case r == '\n':
		s.offset++
		s.line++
		s.column = 1
		s.emit(tokenNewline, start, "")

	case unicode.IsSpace(r):
		s.take(size)

	case r == '/' && s.peek(1) == '/':
		s.emit(tokenComment, start, strings.TrimRight(s.takeWhile(isNotNewline), "\r"))

	case r == '"':
		s.scanString(start)

	case r == '#':
		s.take(1)
		hex := s.takeWhile(isColorPart)
		if (len(hex) != 6 && len(hex) != 8) || strings.ContainsFunc(hex, func(r rune) bool { return !isHex(r) }) {
			s.errors.Add(start, "color #%s must be #rrggbb or #rrggbbaa", hex)
			return
		}
		s.emit(tokenColor, start, hex)

	case isDigit(r):
		s.scanNumber(start)

	case unicode.IsLetter(r) || r == '_':
		s.emit(tokenIdentifier, start, s.takeWhile(isNamePart))

	default:
		for kind := tokenDefine; kind < tokenCount; kind++ {
			if strings.HasPrefix(s.source[s.offset:], punctuation[kind]) {
				s.emit(kind, start, s.take(len(punctuation[kind])))
				return
			}
		}
		s.take(size)
		s.errors.Add(start, "unexpected character %s", strconv.QuoteRune(r))
	}
}

func (s *scanner) scanString(start Position) {
	n := 1
	for {
		if s.offset+n >= len(s.source) || s.source[s.offset+n] == '\n' {
			s.take(n)
			s.errors.Add(start, "string is not closed with '\"'")
			return
		}
		c := s.source[s.offset+n]
		n++
		if c == '\\' && s.offset+n < len(s.source) && s.source[s.offset+n] != '\n' {
			n++
			continue
		}
		if c == '"' {
			break
		}
	}
	raw := s.take(n)
	value, err := strconv.Unquote(raw)
	if err != nil {
		s.errors.Add(start, "invalid string %s", raw)
		return
	}
	s.emit(tokenString, start, value)
}

func (s *scanner) scanNumber(start Position) {
	digits := func(from int) int {
		for isDigit(rune(s.peek(from))) {
			from++
		}
		return from
	}

	n := digits(0)
	kind := tokenInt
	if s.peek(n) == '.' && isDigit(rune(s.peek(n+1))) {
		kind = tokenFloat
		n = digits(n + 1)
	}
	if e := s.peek(n); e == 'e' || e == 'E' {
		exponent := n + 1
		if sign := s.peek(exponent); sign == '+' || sign == '-' {
			exponent++
		}
		if isDigit(rune(s.peek(exponent))) {
			kind = tokenFloat
			n = digits(exponent)
		}
	}
	s.emit(kind, start, s.take(n))
}
