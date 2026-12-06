package syntax

import (
	"fmt"
	"sort"
	"strings"
)

type Position struct {
	File   string
	Line   int
	Column int
}

func (p Position) String() string {
	if p.File != "" {
		return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Column)
	}
	return fmt.Sprintf("%d:%d", p.Line, p.Column)
}

type Diagnostic struct {
	Position Position
	Message  string
}

func (d Diagnostic) String() string {
	return d.Position.String() + ": " + d.Message
}

type Diagnostics []Diagnostic

func (d *Diagnostics) Add(pos Position, format string, args ...any) {
	*d = append(*d, Diagnostic{Position: pos, Message: fmt.Sprintf(format, args...)})
}

func (d Diagnostics) Error() string {
	lines := make([]string, len(d))
	for i, diagnostic := range d {
		lines[i] = diagnostic.String()
	}
	return strings.Join(lines, "\n")
}

func (d Diagnostics) Sort() {
	sort.SliceStable(d, func(i, j int) bool {
		a, b := d[i].Position, d[j].Position
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line || a.Line == b.Line && a.Column < b.Column
	})
}
