package argtypes

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode"
)

const (
	rootSuffix = "_args"
	prefixMark = "\x00"
)

type Args struct {
	structs []*Struct
}

type Struct struct {
	suffix  string
	comment string
	Fields  []Field
}

type Field struct {
	Name     string
	JSONName string
	Required bool
	goType   string
	comment  string
}

type goType struct {
	text     string
	nilable  bool
	nullable bool
	lossy    bool
}

type builder struct {
	root     map[string]any
	structs  []*Struct
	names    map[string]bool
	refs     map[string]string
	building map[string]bool
	hidden   bool
}

func Build(schema map[string]any) *Args {
	raw, err := json.Marshal(schema)
	if err != nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var root map[string]any
	if decoder.Decode(&root) != nil || !hasFixedFields(root) {
		return nil
	}
	b := &builder{root: root, names: map[string]bool{}, refs: map[string]string{}, building: map[string]bool{}}
	b.addStruct(root, b.uniqueName(rootSuffix))
	if b.hidden {
		return nil
	}
	return &Args{structs: b.structs}
}

func hasFixedFields(schema map[string]any) bool {
	if kind, exists := schema["type"]; exists {
		if kinds, _ := typeNames(kind); !slices.Equal(kinds, []string{"object"}) {
			return false
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	if len(properties) == 0 || schema["patternProperties"] != nil || extendsProperties(schema) {
		return false
	}
	switch additional := schema["additionalProperties"].(type) {
	case bool:
		if additional {
			return false
		}
	case map[string]any:
		return false
	}
	for name := range properties {
		if !validJSONName(name) {
			return false
		}
	}
	for _, name := range stringList(schema["required"]) {
		if _, ok := properties[name]; !ok {
			return false
		}
	}
	return true
}

func extendsProperties(schema map[string]any) bool {
	var branches []any
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		list, _ := schema[key].([]any)
		branches = append(branches, list...)
	}
	for _, key := range []string{"if", "then", "else"} {
		if branch, ok := schema[key]; ok {
			branches = append(branches, branch)
		}
	}
	dependent, _ := schema["dependentSchemas"].(map[string]any)
	branches = slices.AppendSeq(branches, maps.Values(dependent))
	for _, branch := range branches {
		m, ok := branch.(map[string]any)
		if ok && (m["properties"] != nil || m["$ref"] != nil || extendsProperties(m)) {
			return true
		}
	}
	return schema["$ref"] != nil
}

func (b *builder) addStruct(schema map[string]any, suffix string) {
	s := &Struct{suffix: suffix, comment: b.comment(schema, false)}
	b.structs = append(b.structs, s)
	properties := schema["properties"].(map[string]any)
	required := stringList(schema["required"])
	used := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		field := Field{Name: uniqueFieldName(name, used), JSONName: name, Required: slices.Contains(required, name)}
		t := b.typeOf(properties[name], suffix+"_"+snakeName(name))
		definition, _ := properties[name].(map[string]any)
		if t.nullable && !field.Required {
			if value, exists := definition["default"]; !exists || value != nil {
				t = goType{text: "any", nilable: true, lossy: true}
			}
		}
		if (t.nullable || !field.Required) && !t.nilable {
			t.text = "*" + t.text
		}
		field.goType = t.text
		field.comment = b.comment(definition, t.lossy)
		s.Fields = append(s.Fields, field)
	}
	slices.SortStableFunc(s.Fields, func(x, y Field) int {
		if x.Required == y.Required {
			return 0
		}
		if x.Required {
			return -1
		}
		return 1
	})
}

func (b *builder) typeOf(value any, suffix string) goType {
	untyped := goType{text: "any", nilable: true, lossy: true}
	schema, ok := value.(map[string]any)
	if !ok {
		return untyped
	}
	if ref, ok := schema["$ref"].(string); ok {
		return b.referenced(ref, suffix)
	}
	kinds, nullable := typeNames(schema["type"])
	if schema["type"] == nil {
		for _, key := range []string{"anyOf", "oneOf", "allOf"} {
			branches, exists := schema[key].([]any)
			if !exists {
				continue
			}
			present := slices.DeleteFunc(slices.Clone(branches), isNullSchema)
			if len(present) != 1 || schema["properties"] != nil {
				return untyped
			}
			t := b.typeOf(present[0], suffix)
			t.nullable = t.nullable || key != "allOf" && len(present) != len(branches)
			return t
		}
		kinds = inferredTypes(schema)
	}
	if len(kinds) != 1 {
		return untyped
	}
	t := b.typeOfKind(kinds[0], schema, suffix)
	t.nullable = nullable
	return t
}

func (b *builder) typeOfKind(kind string, schema map[string]any, suffix string) goType {
	switch kind {
	case "string":
		return goType{text: "string"}
	case "boolean":
		return goType{text: "bool"}
	case "integer":
		return goType{text: "int"}
	case "number":
		return goType{text: "float64"}
	case "array":
		if _, ok := schema["items"].(map[string]any); !ok || schema["prefixItems"] != nil {
			return goType{text: "[]any", nilable: true, lossy: true}
		}
		item := b.typeOf(schema["items"], suffix+"_item")
		return goType{text: "[]" + item.element(), nilable: true, lossy: item.lossy}
	case "object":
		if hasFixedFields(schema) {
			name := b.uniqueName(suffix)
			b.addStruct(schema, name)
			return goType{text: prefixMark + name}
		}
		values, ok := schema["additionalProperties"].(map[string]any)
		if ok && len(values) > 0 && schema["properties"] == nil && schema["patternProperties"] == nil && !extendsProperties(schema) {
			value := b.typeOf(values, suffix+"_value")
			return goType{text: "map[string]" + value.element(), nilable: true, lossy: value.lossy}
		}
		return goType{text: "map[string]any", nilable: true, lossy: true}
	}
	return goType{text: "any", nilable: true, lossy: true}
}

func (t goType) element() string {
	if t.nullable && !t.nilable {
		return "*" + t.text
	}
	return t.text
}

func (b *builder) referenced(ref, suffix string) goType {
	if name, ok := b.refs[ref]; ok {
		if name == "" {
			return goType{text: "any", nilable: true, lossy: true}
		}
		if b.building[ref] {
			return goType{text: "*" + prefixMark + name, nilable: true}
		}
		return goType{text: prefixMark + name}
	}
	target := b.lookup(ref)
	if target == nil {
		return goType{text: "any", nilable: true, lossy: true}
	}
	if !hasFixedFields(target) {
		b.refs[ref] = ""
		defer delete(b.refs, ref)
		return b.typeOf(target, suffix)
	}
	name := b.uniqueName(rootSuffix + "_" + snakeName(ref[strings.LastIndex(ref, "/")+1:]))
	b.refs[ref] = name
	b.building[ref] = true
	b.addStruct(target, name)
	delete(b.building, ref)
	return goType{text: prefixMark + name}
}

func (b *builder) lookup(ref string) map[string]any {
	path, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return nil
	}
	current := b.root
	for part := range strings.SplitSeq(path, "/") {
		part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
		current, ok = current[part].(map[string]any)
		if !ok {
			return nil
		}
	}
	return current
}

func (b *builder) uniqueName(name string) string {
	return unique(name, b.names)
}

func typeNames(value any) ([]string, bool) {
	if name, ok := value.(string); ok {
		return []string{name}, false
	}
	names := stringList(value)
	present := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name == "null" })
	return present, len(present) != len(names)
}

func inferredTypes(schema map[string]any) []string {
	if schema["properties"] != nil {
		return []string{"object"}
	}
	if schema["items"] != nil {
		return []string{"array"}
	}
	values, _ := schema["enum"].([]any)
	if value, ok := schema["const"]; ok {
		values = []any{value}
	}
	for _, value := range values {
		if _, ok := value.(string); !ok {
			return nil
		}
	}
	if len(values) == 0 {
		return nil
	}
	return []string{"string"}
}

func isNullSchema(value any) bool {
	schema, _ := value.(map[string]any)
	return schema["type"] == "null"
}

func stringList(value any) []string {
	list, _ := value.([]any)
	names := make([]string, 0, len(list))
	for _, item := range list {
		if name, ok := item.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

func validJSONName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r) && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
