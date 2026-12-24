package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]es?|copying|notice|copyright|patents|unlicense|third-?party[a-z-]*)([-._].*)?$`)

func cleanText(text string) string {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\f")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func directoryTexts(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, entry := range entries {
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if entry.IsDir() || !licenseFile.MatchString(entry.Name()) || slices.Contains([]string{".go", ".js", ".mjs", ".cjs", ".ts", ".json", ".svg"}, extension) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			return nil, err
		}
		texts = append(texts, cleanText(string(data)))
	}
	return texts, nil
}

func joinTexts(texts []string) string {
	var distinct []string
	for _, text := range texts {
		if text != "" && !slices.Contains(distinct, text) {
			distinct = append(distinct, text)
		}
	}
	return strings.Join(distinct, "\n\n"+strings.Repeat("-", 72)+"\n\n")
}

func classify(text string) string {
	flat := strings.ToLower(strings.Join(strings.Fields(text), " "))
	var found []string
	if strings.Contains(flat, "apache license") {
		found = append(found, "Apache-2.0")
	}
	if strings.Contains(flat, "permission is hereby granted, free of charge") {
		found = append(found, "MIT")
	}
	if strings.Contains(flat, "permission to use, copy, modify, and") {
		found = append(found, "ISC")
	}
	if strings.Contains(flat, "redistribution and use in source and binary forms") {
		if strings.Contains(flat, "neither the name") || strings.Contains(flat, "names of its contributors") {
			found = append(found, "BSD-3-Clause")
		} else {
			found = append(found, "BSD-2-Clause")
		}
	}
	if strings.Contains(flat, "mozilla public license") {
		found = append(found, "MPL-2.0")
	}
	if strings.Contains(flat, "released into the public domain") {
		found = append(found, "Unlicense")
	}
	return strings.Join(found, " AND ")
}
