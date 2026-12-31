package argtypes

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	SourcePrefix   = "sdk.mcp."
	CompiledPrefix = "sdk_mcp_"
)

type Tool struct {
	ExposedName string
	ServerName  string
	ToolName    string
	Schema      map[string]any
}

type Binding struct {
	ExposedName string
	Function    string
	Args        *Args
	aliases     []string
}

type Symbol struct {
	Binding *Binding
	Alias   string
	Struct  *Struct
}

func Bind(tools []Tool) []*Binding {
	owners := map[string]int{}
	bindings := make([]*Binding, len(tools))
	for i, tool := range tools {
		exposed := strings.TrimSpace(tool.ExposedName)
		if exposed == "" {
			exposed = "MCP." + strings.TrimSpace(tool.ServerName) + "." + strings.TrimSpace(tool.ToolName)
		}
		qualified := functionName(tool.ServerName + "_" + tool.ToolName)
		b := &Binding{ExposedName: exposed, Function: qualified, Args: Build(tool.Schema)}
		for _, alias := range []string{functionName(tool.ToolName), qualified, functionName(exposed)} {
			if !slices.Contains(b.aliases, alias) {
				b.aliases = append(b.aliases, alias)
				owners[alias]++
			}
		}
		bindings[i] = b
	}
	for _, b := range bindings {
		b.aliases = slices.DeleteFunc(b.aliases, func(alias string) bool { return owners[alias] > 1 })
		if len(b.aliases) > 0 {
			b.Function = b.aliases[0]
		}
	}
	for _, b := range bindings {
		for _, name := range b.typeNames() {
			owners[name]++
		}
	}
	for _, b := range bindings {
		if slices.ContainsFunc(b.typeNames(), func(name string) bool { return owners[name] > 1 }) {
			b.Args = nil
		}
	}
	return bindings
}

func (b *Binding) typeNames() []string {
	if b.Args == nil {
		return nil
	}
	var names []string
	for _, alias := range b.aliases {
		for _, suffix := range b.Args.suffixes() {
			names = append(names, alias+suffix)
		}
	}
	return names
}

func Symbols(bindings []*Binding) map[string]Symbol {
	symbols := map[string]Symbol{}
	for _, b := range bindings {
		for _, alias := range b.aliases {
			symbols[alias] = Symbol{Binding: b, Alias: alias}
			if b.Args == nil {
				continue
			}
			for _, s := range b.Args.structs {
				symbols[alias+s.suffix] = Symbol{Binding: b, Alias: alias, Struct: s}
			}
		}
	}
	return symbols
}

func (b *Binding) Call() string {
	if b.Args == nil {
		return SourcePrefix + b.Function + "(intent, args)"
	}
	return fmt.Sprintf("%s%s(intent string, args %s%s%s) (json.RawMessage, error)", SourcePrefix, b.Function, SourcePrefix, b.Function, rootSuffix)
}

func (b *Binding) Declaration() string {
	if b.Args == nil {
		return ""
	}
	return b.Args.render(SourcePrefix+b.Function, true)
}

func (b *Binding) Source(aliases []string, jsonPackage, sdkPackage string) string {
	var out strings.Builder
	out.WriteString(b.Args.render(CompiledPrefix+b.Function, false))
	for _, alias := range aliases {
		name := CompiledPrefix + alias
		if alias != b.Function {
			for _, suffix := range b.Args.suffixes() {
				fmt.Fprintf(&out, "type %s%s = %s%s%s\n", name, suffix, CompiledPrefix, b.Function, suffix)
			}
		}
		fmt.Fprintf(&out, "func %s(intent string, args %s%s) (%s.RawMessage, error) {\n\treturn %s.MCPCall(%s, intent, args)\n}\n",
			name, name, rootSuffix, jsonPackage, sdkPackage, strconv.Quote(b.ExposedName))
	}
	return out.String()
}
