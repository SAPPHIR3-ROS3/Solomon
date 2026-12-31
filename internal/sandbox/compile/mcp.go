package compile

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp/argtypes"
)

type MCPToolBinding = argtypes.Tool

type MCPRewrite struct {
	Source       string
	Declarations string
	Signatures   string
}

type sourceEdit struct {
	start int
	end   int
	text  string
}

type mcpRewriter struct {
	fset     *token.FileSet
	symbols  map[string]argtypes.Symbol
	typed    []sourceEdit
	untyped  []sourceEdit
	aliases  map[*argtypes.Binding][]string
	bindings []*argtypes.Binding
	missing  []string
}

func RewriteMCPCalls(src string, tools []MCPToolBinding) (MCPRewrite, error) {
	unchanged := MCPRewrite{Source: src}
	if len(tools) == 0 || !strings.Contains(src, argtypes.SourcePrefix) {
		return unchanged, nil
	}
	r := &mcpRewriter{fset: token.NewFileSet(), symbols: argtypes.Symbols(argtypes.Bind(tools)), aliases: map[*argtypes.Binding][]string{}}
	r.collect(src)
	file, err := parser.ParseFile(r.fset, "main.go", applyEdits(src, r.typed), 0)
	if err != nil {
		return unchanged, errors.New(orchestrateParseError(err, src))
	}
	result := MCPRewrite{Source: applyEdits(src, slices.Concat(r.typed, r.untyped))}
	if len(r.bindings) == 0 {
		return result, nil
	}
	var declarations strings.Builder
	fmt.Fprintf(&declarations, "package main\n\nimport (\n\tmcpjson \"encoding/json\"\n\tmcpsdk %q\n)\n", SDKImportCanonical)
	var signatures []string
	for _, b := range r.bindings {
		declarations.WriteString("\n" + b.Source(r.aliases[b], "mcpjson", "mcpsdk"))
		signatures = append(signatures, b.Call()+"\n"+b.Declaration())
	}
	result.Source += "\nvar _ = sdk.MCPCall\n"
	result.Declarations = declarations.String()
	result.Signatures = strings.Join(signatures, "\n")
	ast.Inspect(file, r.visit)
	if len(r.missing) > 0 {
		return result, errors.New(result.explain(strings.Join(r.missing, "\n")))
	}
	return result, nil
}

func (r MCPRewrite) explain(message string) string {
	if r.Signatures == "" {
		return message
	}
	message = strings.ReplaceAll(message, argtypes.CompiledPrefix, argtypes.SourcePrefix)
	return message + "\nMCP signatures used by this script:\n" + r.Signatures
}

func applyEdits(src string, edits []sourceEdit) string {
	edits = slices.SortedFunc(slices.Values(edits), func(x, y sourceEdit) int { return y.start - x.start })
	for _, edit := range edits {
		src = src[:edit.start] + edit.text + src[edit.end:]
	}
	return src
}

func (r *mcpRewriter) collect(src string) {
	type lexeme struct {
		offset int
		kind   token.Token
		text   string
	}
	file := token.NewFileSet().AddFile("main.go", -1, len(src))
	var scan scanner.Scanner
	scan.Init(file, []byte(src), nil, 0)
	var tokens []lexeme
	for {
		pos, kind, text := scan.Scan()
		tokens = append(tokens, lexeme{file.Offset(pos), kind, text})
		if kind == token.EOF {
			break
		}
	}
	for i := 0; i+5 < len(tokens); i++ {
		t := tokens[i:]
		if t[0].text != "sdk" || t[1].kind != token.PERIOD || t[2].text != "mcp" || t[3].kind != token.PERIOD || t[4].kind != token.IDENT || i > 0 && tokens[i-1].kind == token.PERIOD {
			continue
		}
		symbol, ok := r.symbols[t[4].text]
		if !ok {
			continue
		}
		b := symbol.Binding
		if b.Args == nil {
			if t[5].kind == token.LPAREN {
				r.untyped = append(r.untyped, sourceEdit{t[0].offset, t[5].offset + 1, fmt.Sprintf("sdk.MCPCall(%s, ", strconv.Quote(b.ExposedName))})
			}
			continue
		}
		if _, seen := r.aliases[b]; !seen {
			r.bindings = append(r.bindings, b)
		}
		if !slices.Contains(r.aliases[b], symbol.Alias) {
			r.aliases[b] = append(r.aliases[b], symbol.Alias)
		}
		r.typed = append(r.typed, sourceEdit{t[0].offset, t[4].offset + len(t[4].text), argtypes.CompiledPrefix + t[4].text})
	}
}

func (r *mcpRewriter) visit(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.CallExpr:
		if symbol, ok := r.symbol(n.Fun); ok && symbol.Struct == nil && len(n.Args) == 2 {
			if literal, ok := compositeLiteral(n.Args[1]); ok && len(literal.Elts) == 0 {
				r.checkFields(literal, literal.Type)
			}
		}
	case *ast.CompositeLit:
		if n.Type != nil && len(n.Elts) > 0 {
			r.checkLiteral(n, n.Type)
		}
	}
	return true
}

func (r *mcpRewriter) symbol(expr ast.Expr) (argtypes.Symbol, bool) {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return argtypes.Symbol{}, false
	}
	name, ok := strings.CutPrefix(ident.Name, argtypes.CompiledPrefix)
	if !ok {
		return argtypes.Symbol{}, false
	}
	symbol, ok := r.symbols[name]
	return symbol, ok
}

func (r *mcpRewriter) checkLiteral(literal *ast.CompositeLit, kind ast.Expr) {
	var element ast.Expr
	switch t := kind.(type) {
	case *ast.ArrayType:
		element = t.Elt
	case *ast.MapType:
		element = t.Value
	default:
		r.checkFields(literal, kind)
		return
	}
	if pointer, ok := element.(*ast.StarExpr); ok {
		element = pointer.X
	}
	for _, item := range literal.Elts {
		if pair, ok := item.(*ast.KeyValueExpr); ok {
			item = pair.Value
		}
		if nested, ok := item.(*ast.CompositeLit); ok && nested.Type == nil {
			r.checkLiteral(nested, element)
		}
	}
}

func (r *mcpRewriter) checkFields(literal *ast.CompositeLit, kind ast.Expr) {
	symbol, ok := r.symbol(kind)
	if !ok || symbol.Struct == nil {
		return
	}
	present := map[string]bool{}
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			return
		}
		if key, ok := pair.Key.(*ast.Ident); ok {
			present[key.Name] = true
		}
	}
	position := r.fset.Position(literal.Pos())
	for _, field := range symbol.Struct.Fields {
		if field.Required && !present[field.Name] {
			r.missing = append(r.missing, fmt.Sprintf("%s: %s: missing required field %s (%q); set it in this literal", position, kind.(*ast.Ident).Name, field.Name, field.JSONName))
		}
	}
}

func compositeLiteral(expr ast.Expr) (*ast.CompositeLit, bool) {
	if address, ok := expr.(*ast.UnaryExpr); ok && address.Op == token.AND {
		expr = address.X
	}
	literal, ok := expr.(*ast.CompositeLit)
	return literal, ok && literal.Type != nil
}
