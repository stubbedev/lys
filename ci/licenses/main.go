// Command licenses writes, from packaging/licenses.json, the licences
// each package carries: for every component with an RPM spec, the SPDX
// expression its spec and Nix package take (packaging/licenses.spdx) and
// its Debian copyright (packaging/debian/copyright, its copyright.in and
// a paragraph for each third party its binaries link), and the
// licences of the Nix packages the registry names. A component's binaries are the Go
// packages its justfile builds through packaging/justfile's go-build.
// With -check it fails where a written file is stale, where a linked
// package outside this repository's own code has no licence, or where a
// third_party directory or a licence file of the tree is not listed.
package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/srcroot"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("licenses", flag.ContinueOnError)
	check := flags.Bool("check", false, "fail where a written file differs from what the tree gives, instead of writing it")
	if err := flags.Parse(args); err != nil {
		return err
	}
	root, module, err := srcroot.Module(".")
	if err != nil {
		return err
	}
	files, err := plan(root, module)
	if err != nil {
		return err
	}
	var stale []string
	for _, name := range sortedKeys(files) {
		target := filepath.Join(root, name)
		if !*check {
			if err := atomicfile.WriteFile(target, files[name], 0o644); err != nil {
				return err
			}
			continue
		}
		have, err := os.ReadFile(target) //nolint:gosec // a file of the tree this writes
		if err != nil || !bytes.Equal(have, files[name]) {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("%s do not match packaging/licenses.json and what the packages link: run go run ./ci/licenses", strings.Join(stale, ", "))
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// entry is a third party's licence: its SPDX expression, the files that
// hold its text and notices (relative to its module's root), or else a
// URL its text is at, and the copyright where its texts state none.
type entry struct {
	SPDX      string   `json:"spdx"`
	Texts     []string `json:"texts"`
	URL       string   `json:"url"`
	Copyright string   `json:"copyright"`
	xml       string
}

// registry is packaging/licenses.json: entries by Go import path
// prefix, "std" Go's own; the Nix packages of no component's RPM, whose
// licences are written beside them (lys-docthumb.nix's to
// lys-docthumb.spdx) from the Go packages they build; and the Wayland
// protocols bindings are generated from.
type registry struct {
	Licenses  map[string]entry `json:"licenses"`
	Nix       []string         `json:"nix"`
	Protocols protocols        `json:"protocols"`
}

// protocols are the Wayland protocol XML bindings are generated from:
// their directory, and the licence of each whose own is not the
// default.
type protocols struct {
	Dir     string            `json:"dir"`
	Default string            `json:"default"`
	SPDX    map[string]string `json:"spdx"`
}

// protocolKey is the registry key of a protocol's XML.
func protocolKey(name string) string { return "protocol " + name }

// ownLicense is the licence of this repository's own code.
const ownLicense = "MIT"

// plan is every file the registry writes, by path from the root.
func plan(root, module string) (map[string][]byte, error) {
	data, err := os.ReadFile(filepath.Join(root, "packaging", "licenses.json")) //nolint:gosec // the repository's registry
	if err != nil {
		return nil, err
	}
	var reg registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("packaging/licenses.json: %w", err)
	}
	if err := reg.addProtocols(root); err != nil {
		return nil, err
	}
	if err := checkTree(root, module, reg); err != nil {
		return nil, err
	}
	specs, err := filepath.Glob(filepath.Join(root, "*", "packaging", "rpm", "*.spec.in"))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, spec := range specs {
		component := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(spec))))
		mains, extra, err := built(root, module, component)
		if err != nil {
			return nil, err
		}
		used, err := linked(root, module, reg, mains, extra)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", component, err)
		}
		out[path.Join(component, "packaging", "licenses.spdx")] = []byte(expression(reg, used) + "\n")
		head, err := os.ReadFile(filepath.Join(root, component, "packaging", "debian", "copyright.in")) //nolint:gosec // a component's template
		if err != nil {
			return nil, err
		}
		copyright, err := debianCopyright(head, reg, used)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", component, err)
		}
		out[path.Join(component, "packaging", "debian", "copyright")] = copyright
	}
	for _, file := range reg.Nix {
		mains, err := nixSubPackages(root, module, file)
		if err != nil {
			return nil, err
		}
		used, err := linked(root, module, reg, mains, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out[strings.TrimSuffix(file, ".nix")+".spdx"] = []byte(expression(reg, used) + "\n")
	}
	return out, nil
}

// subPackages is a Nix package's subPackages list.
var subPackages = regexp.MustCompile(`subPackages\s*=\s*\[([^\]]*)\]`)

// nixSubPackages are the Go packages the Nix package file builds, its
// subPackages.
func nixSubPackages(root, module, file string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, file)) //nolint:gosec // a Nix file of the tree the registry names
	if err != nil {
		return nil, err
	}
	m := subPackages.FindSubmatch(data)
	if m == nil {
		return nil, fmt.Errorf("%s names no subPackages", file)
	}
	var out []string
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(m[1], -1) {
		out = append(out, module+"/"+string(q[1]))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s builds no subPackages", file)
	}
	return out, nil
}

// addProtocols adds an entry for each protocol XML of the protocols'
// directory: its licence the registry's for it or the default, its
// text its <copyright> element.
func (reg *registry) addProtocols(root string) error {
	if reg.Protocols.Dir == "" {
		return nil
	}
	files, err := filepath.Glob(filepath.Join(root, reg.Protocols.Dir, "*.xml"))
	if err != nil {
		return err
	}
	for name := range reg.Protocols.SPDX {
		if !slices.Contains(files, filepath.Join(root, reg.Protocols.Dir, name)) {
			return fmt.Errorf("packaging/licenses.json names the protocol %s, which %s does not hold", name, reg.Protocols.Dir)
		}
	}
	for _, f := range files {
		name := filepath.Base(f)
		spdx, ok := reg.Protocols.SPDX[name]
		if !ok {
			spdx = reg.Protocols.Default
		}
		reg.Licenses[protocolKey(name)] = entry{SPDX: spdx, xml: path.Join(reg.Protocols.Dir, name)}
	}
	return nil
}

// generatedFrom finds the protocol XML a generated binding names in its
// first lines.
var generatedFrom = regexp.MustCompile(`protocols/([A-Za-z0-9._-]+\.xml)`)

// bindings are the protocol XML the Go files of a package's directory
// were generated from.
func bindings(dir string, files []string) ([]string, error) {
	var out []string
	for _, f := range files {
		file, err := os.Open(filepath.Join(dir, f)) //nolint:gosec // a source file of the tree
		if err != nil {
			return nil, err
		}
		head := make([]byte, 512)
		n, _ := file.Read(head)
		if err := file.Close(); err != nil {
			return nil, err
		}
		if !bytes.Contains(head[:n], []byte("generated")) {
			continue
		}
		if m := generatedFrom.FindSubmatch(head[:n]); m != nil {
			out = append(out, string(m[1]))
		}
	}
	return out, nil
}

// goBuild is a line of a justfile building Go packages through
// packaging/justfile: go-build's output directory and packages, or
// go-build-in's environment, output directory and packages.
var goBuild = regexp.MustCompile(`packaging/justfile.*\bgo-build(-in)?\s+(.*)$`)

// built are the Go main packages a component's justfile builds into its
// release archive, and the import paths of what else it ships: the
// bundled icons, where it installs them.
func built(root, module, component string) ([]string, []string, error) {
	data, err := os.ReadFile(filepath.Join(root, component, "justfile")) //nolint:gosec // a component's justfile
	if err != nil {
		return nil, nil, err
	}
	var mains, extra []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.Contains(line, "go tool install-icons") {
			extra = append(extra, module+"/desktop/resources")
		}
		m := goBuild.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		args := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(m[2], "{{ ", "{{"), " }}", "}}"))
		skip := 1
		if m[1] != "" {
			skip = 2
		}
		if len(args) <= skip {
			return nil, nil, fmt.Errorf("%s/justfile builds no package: %s", component, strings.TrimSpace(line))
		}
		for _, a := range args[skip:] {
			if !strings.HasPrefix(a, "./") && !strings.HasPrefix(a, "../") {
				return nil, nil, fmt.Errorf("%s/justfile builds %q, no relative package", component, a)
			}
			mains = append(mains, module+"/"+path.Join(component, a))
		}
	}
	if len(mains) == 0 {
		return nil, nil, fmt.Errorf("%s/justfile builds no Go package through packaging/justfile", component)
	}
	return mains, slices.Compact(extra), nil
}

// use is a registry entry a package links, with where its module lies.
type use struct {
	key, dir string
}

// linked are the registry entries mains and extra link, by key.
func linked(root, module string, reg registry, mains, extra []string) (map[string]use, error) {
	list := exec.Command("go", append([]string{"list", "-deps", "-f", "{{.ImportPath}}\t{{.Standard}}\t{{.Dir}}\t{{join .GoFiles \" \"}}\t{{with .Module}}{{.Path}}\t{{.Dir}}{{end}}"}, mains...)...) //nolint:gosec // the packages this repository builds
	list.Dir = root
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("go list -deps %s: %w: %s", strings.Join(mains, " "), err, stderr.Bytes())
	}
	used := map[string]use{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			continue
		}
		pkg, dir, goFiles := f[0], f[2], strings.Fields(f[3])
		if f[1] == "true" {
			used["std"] = use{"std", root}
			continue
		}
		if len(f) < 6 {
			return nil, fmt.Errorf("%s is in no module", pkg)
		}
		mod, modDir := f[4], f[5]
		key, ok := keyOf(reg, pkg)
		switch {
		case ok && mod == module:
			used[key] = use{key, root}
		case ok:
			used[key] = use{key, modDir}
		case mod != module:
			return nil, fmt.Errorf("the package %s of the module %s has no licence in packaging/licenses.json", pkg, mod)
		}
		if mod != module {
			continue
		}
		xmls, err := bindings(dir, goFiles)
		if err != nil {
			return nil, err
		}
		for _, x := range xmls {
			k := protocolKey(x)
			if _, ok := reg.Licenses[k]; !ok {
				return nil, fmt.Errorf("%s is generated from %s, which packaging/licenses.json's protocols do not hold", pkg, x)
			}
			used[k] = use{k, root}
		}
	}
	for _, e := range extra {
		key, ok := keyOf(reg, e)
		if !ok {
			return nil, fmt.Errorf("%s, which the package ships, has no licence in packaging/licenses.json", e)
		}
		used[key] = use{key, root}
	}
	return used, nil
}

// keyOf is the registry's longest import path prefix of pkg.
func keyOf(reg registry, pkg string) (string, bool) {
	best := ""
	for key := range reg.Licenses {
		if (pkg == key || strings.HasPrefix(pkg, key+"/")) && len(key) > len(best) {
			best = key
		}
	}
	return best, best != ""
}

// expression is the SPDX expression of this repository's own licence
// and every licence used: each AND-joined term once, an OR expression
// in parentheses, own first, the rest sorted.
func expression(reg registry, used map[string]use) string {
	terms := map[string]bool{}
	for key := range used {
		for t := range strings.SplitSeq(reg.Licenses[key].SPDX, " AND ") {
			t = strings.TrimSpace(t)
			if strings.Contains(t, " OR ") {
				t = "(" + t + ")"
			}
			terms[t] = true
		}
	}
	delete(terms, ownLicense)
	return strings.Join(append([]string{ownLicense}, sortedKeys(terms)...), " AND ")
}

// copyrightLine is a line of a licence text that states a copyright.
var copyrightLine = regexp.MustCompile(`(?i)(copyright|©)\s*((\(c\)|©)\s*\S|\d)`)

// paragraph is a Debian copyright paragraph of third-party code: the
// keys it covers, their copyright lines, licence and texts.
type paragraph struct {
	keys    []string
	holders []string
	spdx    string
	body    string
}

// debianCopyright is head, then a paragraph for the entries used, those
// of one licence and one text in one paragraph: the files they cover,
// their copyright (as their texts state it, else the registry's), their
// licence, and the text in full.
func debianCopyright(head []byte, reg registry, used map[string]use) ([]byte, error) {
	var paragraphs []*paragraph
	byText := map[string]*paragraph{}
	for _, key := range sortedKeys(used) {
		e, u := reg.Licenses[key], used[key]
		var body strings.Builder
		var holders []string
		if e.URL != "" {
			fmt.Fprintf(&body, " The full text is at %s\n", e.URL)
		}
		texts := e.Texts
		if e.xml != "" {
			texts = []string{e.xml}
		}
		for i, t := range texts {
			data, err := os.ReadFile(filepath.Join(u.dir, t)) //nolint:gosec // a licence file the registry names
			if err != nil {
				return nil, fmt.Errorf("the licence text of %s: %w", key, err)
			}
			if e.xml != "" {
				if data, err = xmlCopyright(data); err != nil {
					return nil, fmt.Errorf("%s: %w", e.xml, err)
				}
			}
			if i > 0 {
				body.WriteString(" .\n")
			}
			for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
				line = strings.TrimRight(line, " \t\r")
				if copyrightLine.MatchString(line) && !slices.Contains(holders, strings.TrimSpace(line)) {
					holders = append(holders, strings.TrimSpace(line))
				}
				if line == "" {
					body.WriteString(" .\n")
					continue
				}
				body.WriteString(" " + line + "\n")
			}
		}
		if len(holders) == 0 {
			if e.Copyright == "" {
				return nil, fmt.Errorf("%s states no copyright: give one in packaging/licenses.json", key)
			}
			holders = []string{e.Copyright}
		}
		id := e.SPDX + "\x00" + body.String()
		p, ok := byText[id]
		if !ok {
			p = &paragraph{spdx: e.SPDX, body: body.String()}
			byText[id] = p
			paragraphs = append(paragraphs, p)
		}
		p.keys = append(p.keys, key)
		for _, h := range holders {
			if !slices.Contains(p.holders, h) {
				p.holders = append(p.holders, h)
			}
		}
	}
	var b bytes.Buffer
	b.Write(bytes.TrimRight(head, "\n"))
	b.WriteString("\n")
	for _, p := range paragraphs {
		files := make([]string, len(p.keys))
		for i, k := range p.keys {
			files[i] = k + "/*"
			if e := reg.Licenses[k]; e.xml != "" {
				files[i] = e.xml
			}
		}
		fmt.Fprintf(&b, "\nFiles: %s\nCopyright: %s\n", strings.Join(files, "\n "), strings.Join(p.holders, "\n "))
		if slices.Contains(p.keys, "std") {
			b.WriteString("Comment: std is Go's standard library, compiled into every binary.\n")
		}
		fmt.Fprintf(&b, "License: %s\n%s", debianExpression(p.spdx), p.body)
	}
	return b.Bytes(), nil
}

// xmlCopyright is a Wayland protocol's <copyright> element's text, its
// lines' common indentation taken off.
func xmlCopyright(data []byte) ([]byte, error) {
	var doc struct {
		Copyright string `xml:"copyright"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.Trim(doc.Copyright, "\n"), "\n")
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	for i, l := range lines {
		if len(l) >= indent && indent > 0 {
			lines[i] = l[indent:]
		}
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// debianExpression is an SPDX expression as a Debian copyright file
// writes one: its operators lower case.
func debianExpression(spdx string) string {
	return strings.NewReplacer(" AND ", " and ", " OR ", " or ").Replace(spdx)
}

// licenceFile is the name of a file of licence terms or notices.
var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|ofl)([-._].*)?$|[-._](licen[cs]e|notice)(\.[a-z]+)?$`)

// checkTree fails where a third_party directory, or a licence file of
// the tree but a component's own LICENSE, is in no registry entry, or
// an entry names a text that is not there.
func checkTree(root, module string, reg registry) error {
	var errs []error
	listed := map[string]bool{}
	for key, e := range reg.Licenses {
		if key != "std" && !strings.HasPrefix(key, module+"/") {
			continue
		}
		for _, t := range e.Texts {
			listed[t] = true
			if _, err := os.Stat(filepath.Join(root, t)); err != nil {
				errs = append(errs, fmt.Errorf("%s names %s: %w", key, t, err))
			}
		}
	}
	list := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	list.Dir = root
	out, err := list.Output()
	if err != nil {
		return fmt.Errorf("git ls-files in %s: %w", root, err)
	}
	dirs := map[string]bool{}
	for p := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if p == "" || strings.Contains("/"+p, "/testdata/") || strings.HasPrefix(p, "docs/") {
			continue
		}
		parts := strings.Split(p, "/")
		for i := 1; i+2 < len(parts); i++ {
			if parts[i] == "third_party" {
				dirs[strings.Join(parts[:i+2], "/")] = true
			}
		}
		name := path.Base(p)
		if !licenceFile.MatchString(name) || strings.HasSuffix(name, ".go") || (name == "LICENSE" && !strings.Contains(path.Dir(p), "/")) {
			continue
		}
		if !listed[p] {
			errs = append(errs, fmt.Errorf("the licence file %s is in no entry of packaging/licenses.json", p))
		}
	}
	for _, d := range sortedKeys(dirs) {
		if _, ok := reg.Licenses[module+"/"+d]; !ok {
			errs = append(errs, fmt.Errorf("the third-party directory %s has no licence in packaging/licenses.json", d))
		}
	}
	return errors.Join(errs...)
}
