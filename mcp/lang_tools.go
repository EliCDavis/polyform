package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/EliCDavis/polyform/generator/lang"
	"github.com/EliCDavis/polyform/generator/lang/catalog"
	"github.com/EliCDavis/polyform/generator/lang/syntax"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type BuildSourceInput struct {
	Path string `json:"path" jsonschema:"the .pf source file; relative to the active project folder when one is open"`
}

type BuildSourceOutput struct {
	Path      string   `json:"path"`
	Nodes     int      `json:"nodes"`
	Subgraphs []string `json:"subgraphs,omitempty"`
	Producers []string `json:"producers,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
}

func (s *Server) projectPath(path string) string {
	if path != "" && !filepath.IsAbs(path) && s.projectDir != "" {
		return filepath.Join(s.projectDir, path)
	}
	return path
}

func (s *Server) buildSource(ctx context.Context, req *mcpsdk.CallToolRequest, in BuildSourceInput) (*mcpsdk.CallToolResult, BuildSourceOutput, error) {
	var out BuildSourceOutput
	var err error
	s.atomic(&err, func() error {
		path := s.projectPath(in.Path)
		if path == "" {
			return fmt.Errorf("pass 'path', the .pf file to build")
		}
		out.Path = path
		src, e := os.ReadFile(path)
		if e != nil {
			return e
		}

		sources := sourceLines{dir: filepath.Dir(path), files: map[string][]string{filepath.Base(path): strings.Split(string(src), "\n")}}
		file, e := syntax.ParseFile(filepath.Base(path), string(src))
		if e != nil {
			return sources.errors(e)
		}
		result, e := lang.Compile(file, s.nodes, lang.Options{Path: path})
		for _, w := range result.Warnings {
			out.Warnings = append(out.Warnings, w.String()+sources.quote(w.Position))
		}
		if e != nil {
			return sources.errors(e)
		}
		outline := s.graph.Metadata(outlineMetadataKey)
		if e := lang.Load(s.graph, result); e != nil {
			return e
		}
		if outline != nil {
			s.graph.SetMetadata(outlineMetadataKey, outline)
		}
		s.graph.SetMetadata(sourceMetadataKey, filepath.Base(path))

		out.Nodes = len(result.App.Nodes)
		for id, sub := range result.App.SubGraphs {
			out.Subgraphs = append(out.Subgraphs, id)
			out.Nodes += len(sub.Nodes)
		}
		for name := range result.App.Producers {
			out.Producers = append(out.Producers, name)
		}
		sort.Strings(out.Subgraphs)
		sort.Strings(out.Producers)
		return nil
	})
	return nil, out, err
}

const sourceMetadataKey = "source"

type sourceLines struct {
	dir   string
	files map[string][]string
}

func (s sourceLines) errors(err error) error {
	var list syntax.Diagnostics
	if !errors.As(err, &list) {
		return err
	}
	msgs := make([]string, len(list))
	for i, e := range list {
		msgs[i] = e.String() + s.quote(e.Position)
	}
	return errors.New(strings.Join(msgs, "\n"))
}

func (s sourceLines) quote(pos syntax.Position) string {
	lines, ok := s.files[pos.File]
	if !ok {
		data, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(pos.File)))
		if err != nil {
			return ""
		}
		lines = strings.Split(string(data), "\n")
		s.files[pos.File] = lines
	}
	return quoteSource(lines, pos)
}

func quoteSource(source []string, pos syntax.Position) string {
	if pos.Line < 1 || pos.Line > len(source) {
		return ""
	}
	line := strings.TrimRight(source[pos.Line-1], "\r")
	var caret strings.Builder
	for i, r := range []rune(line) {
		if i >= pos.Column-1 {
			break
		}
		if r == '\t' {
			caret.WriteRune('\t')
		} else {
			caret.WriteRune(' ')
		}
	}
	return "\n\t" + line + "\n\t" + caret.String() + "^"
}

type SourceSignaturesInput struct {
	Names []string `json:"names,omitempty" jsonschema:"node types (primitives.UvSphere, parameter.Value[float64]) or whole packages (primitives)"`
	Query string   `json:"query,omitempty" jsonschema:"words to find nodes by, matched against names, descriptions, ports and keywords: 'vector length', 'remainder'"`
}

type SourceSignaturesOutput struct {
	Signatures []string `json:"signatures,omitempty"`
	Matches    []string `json:"matches,omitempty" jsonschema:"nodes the query found, as .pf names with their descriptions; pass names back to see signatures"`
}

func (s *Server) sourceSignatures(ctx context.Context, req *mcpsdk.CallToolRequest, in SourceSignaturesInput) (*mcpsdk.CallToolResult, SourceSignaturesOutput, error) {
	var out SourceSignaturesOutput
	if in.Query == "" && len(in.Names) == 0 {
		return nil, out, fmt.Errorf("pass 'names' to read signatures or 'query' to search")
	}
	if in.Query != "" {
		out.Matches = s.sourceSearch(in.Query, 25)
	}
	if len(in.Names) == 0 {
		return nil, out, nil
	}
	signatures, err := s.nodes.Signatures(in.Names)
	out.Signatures = signatures
	if err == nil {
		return nil, out, nil
	}
	var found []string
	for _, name := range in.Names {
		if _, missing := s.nodes.Signatures([]string{name}); missing != nil {
			found = append(found, s.sourceSearch(strings.NewReplacer(".", " ", "[", " ", "]", " ").Replace(name), 8)...)
		}
	}
	if len(found) > 0 {
		err = fmt.Errorf("%w\nsearching for it found:\n\t%s", err, strings.Join(found, "\n\t"))
	}
	return nil, out, err
}

func (s *Server) sourceSearch(query string, limit int) []string {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil
	}
	candidates := s.graph.BuildSchemaForAllNodeTypes()
	total, results := searchAllTerms(candidates, terms, limit)
	if total == 0 && len(terms) > 1 {
		_, results = searchAnyTerm(candidates, terms, limit)
	}
	matches := make([]string, 0, len(results))
	for _, r := range results {
		line := catalog.SourceName(r.Type)
		if r.Info != "" {
			line += " — " + r.Info
		}
		matches = append(matches, line)
	}
	return matches
}

type SourceReferenceInput struct{}

type SourceReferenceOutput struct {
	Reference string `json:"reference"`
}

func (s *Server) sourceReference(ctx context.Context, req *mcpsdk.CallToolRequest, in SourceReferenceInput) (*mcpsdk.CallToolResult, SourceReferenceOutput, error) {
	return nil, SourceReferenceOutput{Reference: lang.Reference}, nil
}

func (s *Server) registerLangTools() {
	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "source_reference",
		Description: "The .pf language: syntax and rules for the files build_source compiles. Read it once before writing one.",
	}, s.sourceReference)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "build_source",
		Description: "Compile a .pf source file and replace the current graph with the result. Edit the file with your own file tools, then call this; errors and warnings come back as file:line:col, each with the offending line quoted. The outline survives the rebuild.",
	}, s.buildSource)

	mcpsdk.AddTool(s.sdk, &mcpsdk.Tool{
		Name:        "source_signatures",
		Description: "Find nodes and print them as .pf call signatures. 'query' searches every node by what it does; 'names' prints the signatures of node types or whole packages. Search before deciding a node does not exist: the math functions in the reference are shorthand for a few nodes, not the whole catalog.",
	}, s.sourceSignatures)
}
