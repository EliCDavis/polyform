package catalog

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (c *Catalog) Signatures(names []string) ([]string, error) {
	var out, missing []string
	for _, name := range names {
		name = strings.ReplaceAll(strings.TrimSpace(name), " ", "")
		if node, found := c.Node(name); found {
			out = append(out, signature(name, node))
			continue
		}
		var inPackage []string
		for candidate := range c.types {
			if pkg, _, _ := strings.Cut(candidate, "."); pkg == name {
				inPackage = append(inPackage, candidate)
			}
		}
		if len(inPackage) == 0 {
			if suggestions := c.Suggest(name); len(suggestions) > 0 {
				name += " (did you mean " + strings.Join(suggestions, ", ") + ")"
			}
			missing = append(missing, name)
			continue
		}
		slices.Sort(inPackage)
		for _, candidate := range inPackage {
			node, _ := c.Node(candidate)
			out = append(out, signature(candidate, node))
		}
	}
	if len(missing) > 0 {
		return out, fmt.Errorf("no node type or package named %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func signature(name string, node *Node) string {
	if node == nil {
		return name + " (not a node)"
	}

	parameters := make([]string, 0, len(node.Inputs))
	parameterDocs := make([]string, 0, len(node.Inputs))
	for _, port := range slices.Sorted(maps.Keys(node.Inputs)) {
		in := node.Inputs[port]
		typ := in.Type
		if typ == "" {
			typ = Any
		}
		if in.Variadic {
			typ = "[...]" + typ
		}
		parameter := strings.ReplaceAll(port, " ", "") + " " + string(typ)
		if in.Default != "" {
			parameter += " = " + in.Default
		}
		parameters = append(parameters, parameter)
		parameterDocs = append(parameterDocs, in.Description)
	}

	results := make([]string, 0, len(node.Outputs))
	resultDocs := make([]string, 0, len(node.Outputs))
	for _, port := range slices.Sorted(maps.Keys(node.Outputs)) {
		results = append(results, strings.ReplaceAll(port, " ", "")+" "+string(node.Outputs[port].Type))
		resultDocs = append(resultDocs, node.Outputs[port].Description)
	}

	line := name + portList(parameters, parameterDocs) + " " + portList(results, resultDocs)
	if info := firstSentence(node.Info); info != "" {
		line = "// " + info + "\n" + line
	}
	return line
}

func portList(ports, docs []string) string {
	if !slices.ContainsFunc(docs, func(d string) bool { return d != "" }) {
		return "(" + strings.Join(ports, ", ") + ")"
	}
	var b strings.Builder
	b.WriteString("(\n")
	for i, p := range ports {
		b.WriteString("\t" + p + ",")
		if docs[i] != "" {
			b.WriteString(" // " + strings.Join(strings.Fields(docs[i]), " "))
		}
		b.WriteString("\n")
	}
	b.WriteString(")")
	return b.String()
}

func firstSentence(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.Index(text, ". "); i != -1 {
		return text[:i+1]
	}
	return text
}
