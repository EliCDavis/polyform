package lower

import (
	"path/filepath"
	"slices"

	"github.com/EliCDavis/polyform/generator/lang/syntax"
)

func directory(path string) string {
	if path == "" {
		return "."
	}
	return filepath.Dir(path)
}

func (l *lowerer) importFiles(file *syntax.File, from string) {
	for _, imp := range file.Imports {
		path := filepath.Join(directory(from), filepath.FromSlash(imp.Path))
		if l.imported[path] {
			continue
		}
		l.imported[path] = true
		data, err := l.options.ReadFile(path)
		if err != nil {
			l.report(imp.Position, "import %q: %v", imp.Path, err)
			continue
		}
		name := filepath.ToSlash(path)
		if relative, err := filepath.Rel(directory(l.options.Path), path); err == nil {
			name = filepath.ToSlash(relative)
		}
		imported, err := syntax.ParseFile(name, string(data))
		if err != nil {
			l.errors = append(l.errors, err.(syntax.Diagnostics)...)
			continue
		}
		l.importFiles(imported, path)
		l.declare(imported, false)
	}
}

func (l *lowerer) declareShared(bindings []*syntax.Binding) {
	values := make(map[string]syntax.Expression, len(bindings))
	for _, binding := range bindings {
		values[binding.Name] = binding.Value
	}
	visiting := make(map[string]bool)
	var shared func(name string) bool
	shared = func(name string) bool {
		value, local := values[name]
		if !local {
			return l.root.symbols[name] != nil
		}
		if visiting[name] {
			return false
		}
		visiting[name] = true
		defer delete(visiting, name)
		return l.readsOnlyConstants(value, shared)
	}
	for _, binding := range bindings {
		if !shared(binding.Name) {
			l.warn(binding.Position, "%s is ignored: an imported file shares its graphs, enums and constants, nothing else", binding.Name)
		} else if l.declareBinding(l.root, binding) != nil {
			l.root.used[binding.Name] = true
		}
	}
}

func (l *lowerer) declare(file *syntax.File, isRoot bool) {
	var imported []*syntax.Binding
	for _, declaration := range file.Declarations {
		switch d := declaration.(type) {
		case *syntax.Binding:
			if isRoot {
				l.declareBinding(l.root, d)
			} else {
				imported = append(imported, d)
			}
		case *syntax.Graph:
			l.checkNotReserved(d.Name, d.Position)
			if previous, taken := l.graphs[d.Name]; taken {
				l.report(d.Position, "graph %s is already declared at %s", d.Name, previous.Position)
			} else if _, taken := l.enums[d.Name]; taken {
				l.report(d.Position, "%s is already declared as an enum", d.Name)
			} else {
				l.graphs[d.Name] = d
			}
		case *syntax.Enum:
			l.checkNotReserved(d.Name, d.Position)
			if previous, taken := l.enums[d.Name]; taken {
				l.report(d.Position, "enum %s is already declared at %s", d.Name, previous.Position)
			} else if _, taken := l.graphs[d.Name]; taken {
				l.report(d.Position, "%s is already declared as a graph", d.Name)
			} else {
				l.enums[d.Name] = d
			}
		}
	}
	l.declareShared(imported)
}

func (l *lowerer) checkNotReserved(name string, pos syntax.Position) {
	if _, declares := declarations[name]; declares || slices.Contains(syntax.Keywords, name) {
		l.report(pos, "%s is reserved; pick another name", name)
	}
}

func (l *lowerer) declareBinding(s *scope, d *syntax.Binding) *symbol {
	if s == l.root {
		l.checkNotReserved(d.Name, d.Position)
	}
	if previous, taken := s.symbols[d.Name]; taken {
		l.report(d.Position, "%s is already declared at %s", d.Name, previous.position)
		return nil
	}
	sym := &symbol{
		scope:       s,
		id:          d.Name,
		name:        d.Name,
		position:    d.Position,
		description: d.Description,
		expression:  d.Value,
		embed:       d.Embed,
	}
	s.symbols[d.Name] = sym
	s.order = append(s.order, d.Name)
	return sym
}
