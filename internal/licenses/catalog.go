package licenses

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"
)

const (
	GroupComponent = "component"
	GroupGo        = "go"
	GroupNPM       = "npm"
	GroupCredit    = "credit"
)

type Entry struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	License string `json:"license"`
	Link    string `json:"link,omitempty"`
	Text    int    `json:"text"`
}

type Catalog struct {
	Entries []Entry  `json:"entries"`
	Texts   []string `json:"texts"`
}

//go:embed catalog.json
var rawCatalog []byte

var load = sync.OnceValues(func() (Catalog, error) {
	var catalog Catalog
	if err := json.Unmarshal(rawCatalog, &catalog); err != nil {
		return Catalog{}, fmt.Errorf("read license catalog: %w", err)
	}
	for _, entry := range catalog.Entries {
		if entry.Text < 0 || entry.Text >= len(catalog.Texts) {
			return Catalog{}, fmt.Errorf("license catalog: %s has no text", entry.Name)
		}
	}
	return catalog, nil
})

func Load() (Catalog, error) { return load() }

func Raw() []byte { return rawCatalog }

func (c Catalog) Names() []string {
	names := make([]string, len(c.Entries))
	for i, entry := range c.Entries {
		names[i] = entry.Name
	}
	return names
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

func ShortName(name string) string {
	base := path.Base(name)
	if majorVersion.MatchString(base) {
		base = path.Base(path.Dir(name))
	}
	return base
}

func (c Catalog) Find(query string) []Entry {
	query = strings.ToLower(strings.Join(strings.Fields(query), " "))
	if query == "" {
		return nil
	}
	matchers := []func(string) bool{
		func(name string) bool { return name == query },
		func(name string) bool { return ShortName(name) == query },
		func(name string) bool { return strings.Contains(name, query) },
	}
	for _, matches := range matchers {
		var found []Entry
		for _, entry := range c.Entries {
			if matches(strings.ToLower(entry.Name)) {
				found = append(found, entry)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}
