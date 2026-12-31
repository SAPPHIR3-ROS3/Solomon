package argtypes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

const maxDetailDepth = 8

var structuralKeywords = []string{"$defs", "$schema", "additionalProperties", "definitions", "description", "properties", "required", "title", "type"}

func (b *builder) comment(schema map[string]any, whole bool) string {
	description, _ := schema["description"].(string)
	details := b.constraints(schema, 0)
	if whole {
		details = maps.Clone(schema)
		delete(details, "description")
	}
	parts := strings.Fields(description)
	if len(details) > 0 {
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		if encoder.Encode(details) == nil {
			parts = append(parts, strings.TrimSpace(encoded.String()))
		}
	}
	text := strings.Join(parts, " ")
	b.hidden = b.hidden || strings.Contains(text, `"$ref"`)
	return text
}

func (b *builder) constraints(schema map[string]any, depth int) map[string]any {
	details := map[string]any{}
	maps.Copy(details, schema)
	for _, key := range structuralKeywords {
		delete(details, key)
	}
	if value, exists := details["default"]; exists && value == nil {
		delete(details, "default")
	}
	if depth > maxDetailDepth {
		return details
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if element, ok := schema[key].(map[string]any); ok {
			delete(details, key)
			if inner := b.elementDetails(element, depth); len(inner) > 0 {
				details[key] = inner
			}
		}
	}
	if ref, ok := schema["$ref"].(string); ok {
		if target := b.lookup(ref); target != nil {
			delete(details, "$ref")
			b.inherit(details, target, depth)
		}
	}
	if schema["type"] != nil {
		return details
	}
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		branches, _ := schema[key].([]any)
		for _, branch := range branches {
			if definition, ok := branch.(map[string]any); ok && !isNullSchema(branch) {
				delete(details, key)
				b.inherit(details, definition, depth)
			}
		}
	}
	return details
}

func (b *builder) inherit(details, source map[string]any, depth int) {
	for name, value := range b.elementDetails(source, depth) {
		if _, exists := details[name]; !exists {
			details[name] = value
		}
	}
}

func (b *builder) elementDetails(schema map[string]any, depth int) map[string]any {
	if hasFixedFields(schema) {
		return nil
	}
	details := b.constraints(schema, depth+1)
	if description, ok := schema["description"].(string); ok && description != "" {
		details["description"] = description
	}
	return details
}

func (a *Args) suffixes() []string {
	names := make([]string, len(a.structs))
	for i, s := range a.structs {
		names[i] = s.suffix
	}
	return names
}

func (a *Args) find(suffix string) *Struct {
	for _, s := range a.structs {
		if s.suffix == suffix {
			return s
		}
	}
	return nil
}

func (a *Args) render(prefix string, documented bool) string {
	var out strings.Builder
	for i, s := range a.structs {
		if i > 0 {
			out.WriteByte('\n')
		}
		fmt.Fprintf(&out, "type %s%s struct {", prefix, s.suffix)
		if documented && s.comment != "" {
			out.WriteString(" // " + s.comment)
		}
		out.WriteByte('\n')
		for _, field := range s.Fields {
			tag := field.JSONName
			if !field.Required {
				tag += ",omitzero"
			} else if tag == "-" {
				tag += ","
			}
			fmt.Fprintf(&out, "\t%s %s `json:%s`", field.Name, strings.ReplaceAll(field.goType, prefixMark, prefix), strconv.Quote(tag))
			if documented {
				var notes []string
				if field.Required {
					notes = append(notes, "required.")
				}
				if field.comment != "" {
					notes = append(notes, field.comment)
				}
				if len(notes) > 0 {
					out.WriteString(" // " + strings.Join(notes, " "))
				}
			}
			out.WriteByte('\n')
		}
		out.WriteString("}\n")
	}
	return out.String()
}
