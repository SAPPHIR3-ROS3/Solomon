package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

const catalogPath = "internal/licenses/catalog.json"

type source struct {
	name, group, license, link, text string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat(catalogPath[:strings.LastIndex(catalogPath, "/")]); err != nil {
		return fmt.Errorf("run this command from the repository root: %w", err)
	}
	var sources []source
	for _, collect := range []func() ([]source, error){components, goModules, npmPackages} {
		found, err := collect()
		if err != nil {
			return err
		}
		sources = append(sources, found...)
	}
	catalog, err := build(sources)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(catalog); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.FromSlash(catalogPath), output.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d projects, %d texts, %d KB\n", catalogPath, len(catalog.Entries), len(catalog.Texts), output.Len()/1024)
	return nil
}

func build(sources []source) (licenses.Catalog, error) {
	sources = append(sources,
		source{"Cortex (LifeOS)", licenses.GroupCredit, "Memory management", "https://github.com/danielmiessler/LifeOS", "Cortex, part of Daniel Miessler’s LifeOS, inspired how Solomon extracts memories from conversations, recalls relevant facts and consolidates duplicate or outdated memories."},
		source{"MemPalace", licenses.GroupCredit, "Memory structure", "https://github.com/MemPalace/mempalace", "MemPalace inspired Solomon’s organization of memories into wings, rooms and drawers. Links connect related memories, and tunnels connect rooms with the same name across wings."},
	)
	order := []string{licenses.GroupComponent, licenses.GroupGo, licenses.GroupNPM, licenses.GroupCredit}
	slices.SortStableFunc(sources, func(a, b source) int {
		return cmp.Or(
			cmp.Compare(slices.Index(order, a.group), slices.Index(order, b.group)),
			cmp.Compare(strings.ToLower(licenses.ShortName(a.name)), strings.ToLower(licenses.ShortName(b.name))),
			cmp.Compare(a.name, b.name),
		)
	})
	var catalog licenses.Catalog
	indexes := map[string]int{}
	for _, item := range sources {
		text := cleanText(item.text)
		if text == "" {
			return catalog, fmt.Errorf("%s has no license text; add one in scripts/licenses/texts", item.name)
		}
		if item.license == "" {
			item.license = classify(text)
		}
		if item.license == "" {
			return catalog, fmt.Errorf("%s has an unknown license; name it in scripts/licenses", item.name)
		}
		index, ok := indexes[text]
		if !ok {
			index = len(catalog.Texts)
			indexes[text] = index
			catalog.Texts = append(catalog.Texts, text)
		}
		catalog.Entries = append(catalog.Entries, licenses.Entry{
			Name: item.name, Group: item.group, License: item.license, Link: item.link, Text: index,
		})
	}
	return catalog, nil
}
