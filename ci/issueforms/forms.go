package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"text/template"
)

//go:embed templates
var templates embed.FS

// outputs maps each file this writes, from the repository's root, to the
// template of templates it is written from.
var outputs = map[string]string{
	".github/ISSUE_TEMPLATE/bug_report.yml":      "bug_report.yml.tmpl",
	".github/ISSUE_TEMPLATE/feature_request.yml": "feature_request.yml.tmpl",
	".github/workflows/issue-labeler.yml":        "issue-labeler.yml.tmpl",
}

// leftDelim and rightDelim set the templates' actions apart from the
// workflow's own ${{ }} expressions.
const leftDelim, rightDelim = "[[", "]]"

type formData struct {
	Areas  []area
	Unsure string
}

var funcs = template.FuncMap{
	"quote":    quote,
	"labelMap": labelMap,
}

// render is each file of outputs as the areas give it.
func render(areas []area) (map[string][]byte, error) {
	parsed, err := template.New("").Delims(leftDelim, rightDelim).Funcs(funcs).ParseFS(templates, "templates/*.tmpl")
	if err != nil {
		return nil, fmt.Errorf("parse the templates: %w", err)
	}
	data := formData{Areas: areas, Unsure: unsureArea}
	files := make(map[string][]byte, len(outputs))
	for target, name := range outputs {
		var buf bytes.Buffer
		if err := parsed.ExecuteTemplate(&buf, name, data); err != nil {
			return nil, fmt.Errorf("render %s from %s: %w", target, path.Join("templates", name), err)
		}
		files[target] = buf.Bytes()
	}
	return files, nil
}

// stale is the files of files whose content in tree differs, sorted.
func stale(tree fs.FS, files map[string][]byte) []string {
	var names []string
	for _, name := range sortedKeys(files) {
		have, err := fs.ReadFile(tree, name)
		if err != nil || !bytes.Equal(have, files[name]) {
			names = append(names, name)
		}
	}
	return names
}

// quote is s as a double-quoted scalar, which YAML and JavaScript both read.
func quote(s string) (string, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("quote %q: %w", s, err)
	}
	return string(data), nil
}

// labelMap is the object from each area's title to its label, as a
// JavaScript literal whose lines after the first carry indent.
func labelMap(indent string, areas []area) (string, error) {
	m := make(map[string]string, len(areas))
	for _, a := range areas {
		m[a.Title] = a.Label
	}
	data, err := json.MarshalIndent(m, indent, strings.Repeat(" ", 4))
	if err != nil {
		return "", fmt.Errorf("encode the label map: %w", err)
	}
	return string(data), nil
}
