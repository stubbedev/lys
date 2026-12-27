// Command licenses writes, from packaging/licenses.json, the licences
// each package carries: for every component with an RPM spec, the SPDX
// expression its spec and Nix package take (packaging/licenses.spdx) and
// the copyright file each of its packages installs, in Debian's format
// (packaging/debian/copyright: the component's own LICENSE and a
// paragraph for each third party its binaries link), and the same two
// files for the Nix packages the registry names. A component's
// binaries are the Go packages its dist recipe builds through
// packaging/justfile's go-build (ci/internal/justfile).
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
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ci/internal/justfile"
	"github.com/stubbedev/lys/ci/internal/nix"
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
	files, err := repository{tree: os.DirFS(root), tools: goTools{root: root, module: module}, module: module}.plan()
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
		return fmt.Errorf("%s do not match %s and what the packages link: run go run ./ci/licenses", strings.Join(stale, ", "), registryFile)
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
// lys-docthumb.spdx and lys-docthumb.copyright) from the Go packages
// they build; and the Wayland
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

const registryFile = "packaging/licenses.json"

// repository is the tree of the module module, and the tools that list
// what its packages link and which of its files git tracks.
type repository struct {
	tree   fs.FS
	tools  toolchain
	module string
}

// plan is every file the registry writes, by path from the root.
func (r repository) plan() (map[string][]byte, error) {
	data, err := fs.ReadFile(r.tree, registryFile)
	if err != nil {
		return nil, err
	}
	var reg registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("%s: %w", registryFile, err)
	}
	if err := reg.addProtocols(r.tree); err != nil {
		return nil, err
	}
	if err := r.checkTree(reg); err != nil {
		return nil, err
	}
	specs, err := fs.Glob(r.tree, "*/packaging/rpm/*.spec.in")
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, spec := range specs {
		component, _, _ := strings.Cut(spec, "/")
		s, err := r.built(component)
		if err != nil {
			return nil, err
		}
		used, err := r.linked(reg, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", component, err)
		}
		packaging := path.Join(component, "packaging")
		out[path.Join(packaging, "licenses.spdx")] = []byte(expression(reg, used) + "\n")
		if out[path.Join(packaging, "debian", "copyright")], err = r.debianCopyright(component, reg, used); err != nil {
			return nil, fmt.Errorf("%s: %w", component, err)
		}
	}
	for _, file := range reg.Nix {
		mains, err := r.nixSubPackages(file)
		if err != nil {
			return nil, err
		}
		used, err := r.linked(reg, shipped{mains: mains})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		component, _, _ := strings.Cut(file, "/")
		name := strings.TrimSuffix(file, ".nix")
		out[name+".spdx"] = []byte(expression(reg, used) + "\n")
		if out[name+".copyright"], err = r.debianCopyright(component, reg, used); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return out, nil
}

// nixSubPackages are the Go packages the Nix package file builds, its
// subPackages.
func (r repository) nixSubPackages(file string) ([]string, error) {
	f, err := nix.Read(r.tree, file)
	if err != nil {
		return nil, err
	}
	dirs, err := nix.SubPackages([]*nix.File{f})
	if err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("%s builds no subPackages", file)
	}
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = r.module + "/" + d
	}
	return out, nil
}

// addProtocols adds an entry for each protocol XML of the protocols'
// directory: its licence the registry's for it or the default, its
// text its <copyright> element.
func (reg *registry) addProtocols(tree fs.FS) error {
	if reg.Protocols.Dir == "" {
		return nil
	}
	files, err := fs.Glob(tree, path.Join(reg.Protocols.Dir, "*.xml"))
	if err != nil {
		return err
	}
	for name := range reg.Protocols.SPDX {
		if !slices.Contains(files, path.Join(reg.Protocols.Dir, name)) {
			return fmt.Errorf("%s names the protocol %s, which %s does not hold", registryFile, name, reg.Protocols.Dir)
		}
	}
	for _, f := range files {
		name := path.Base(f)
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
// in tree were generated from.
func bindings(tree fs.FS, dir string, files []string) ([]string, error) {
	var out []string
	for _, f := range files {
		head, err := readHead(tree, path.Join(dir, f))
		if err != nil {
			return nil, err
		}
		if !bytes.Contains(head, []byte("generated")) {
			continue
		}
		if m := generatedFrom.FindSubmatch(head); m != nil {
			out = append(out, string(m[1]))
		}
	}
	return out, nil
}

// readHead is the first bytes of the file name in tree, where a
// generated file says what it was generated from.
func readHead(tree fs.FS, name string) (_ []byte, err error) {
	file, err := tree.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return head[:n], nil
}

// shipped is what a package ships: the Go main packages it builds, and
// the import paths of what else it carries.
type shipped struct {
	mains, extra []string
}

// built is what a component's dist recipe ships in its release archive
// (justfile.ReadDist): its Go main packages, and the bundled icons,
// where it installs them.
func (r repository) built(component string) (shipped, error) {
	data, err := fs.ReadFile(r.tree, path.Join(component, "justfile"))
	if err != nil {
		return shipped{}, err
	}
	dist, err := justfile.ReadDist(component, string(data))
	if err != nil {
		return shipped{}, err
	}
	s := shipped{mains: make([]string, len(dist.Packages))}
	for i, p := range dist.Packages {
		s.mains[i] = r.module + "/" + p
	}
	if strings.Contains(justfile.RecipeBody(string(data), "dist"), "go tool install-icons") {
		s.extra = append(s.extra, r.module+"/desktop/resources")
	}
	return s, nil
}

// use is a registry entry a package links, with the files its licence
// texts are in: the repository's, or its module's.
type use struct {
	key   string
	texts fs.FS
}

// linked are the registry entries what s ships links, by key.
func (r repository) linked(reg registry, s shipped) (map[string]use, error) {
	pkgs, err := r.tools.Packages(s.mains)
	if err != nil {
		return nil, err
	}
	used := map[string]use{}
	for _, p := range pkgs {
		if p.Standard {
			used["std"] = use{"std", r.tree}
			continue
		}
		if p.Module == "" {
			return nil, fmt.Errorf("%s is in no module", p.ImportPath)
		}
		own := p.Module == r.module
		key, ok := keyOf(reg, p.ImportPath)
		switch {
		case ok && own:
			used[key] = use{key, r.tree}
		case ok:
			used[key] = use{key, r.tools.ModuleFiles(p.ModuleDir)}
		case !own:
			return nil, fmt.Errorf("the package %s of the module %s has no licence in %s", p.ImportPath, p.Module, registryFile)
		}
		if !own {
			continue
		}
		xmls, err := bindings(r.tree, p.Dir, p.GoFiles)
		if err != nil {
			return nil, err
		}
		for _, x := range xmls {
			k := protocolKey(x)
			if _, ok := reg.Licenses[k]; !ok {
				return nil, fmt.Errorf("%s is generated from %s, which %s's protocols do not hold", p.ImportPath, x, registryFile)
			}
			used[k] = use{k, r.tree}
		}
	}
	for _, e := range s.extra {
		key, ok := keyOf(reg, e)
		if !ok {
			return nil, fmt.Errorf("%s, which the package ships, has no licence in %s", e, registryFile)
		}
		used[key] = use{key, r.tree}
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
// in one pair of parentheses whether or not its entry wrote them, own
// first, the rest sorted.
func expression(reg registry, used map[string]use) string {
	terms := map[string]bool{}
	for key := range used {
		for t := range strings.SplitSeq(reg.Licenses[key].SPDX, " AND ") {
			t = strings.TrimSpace(t)
			if strings.Contains(t, " OR ") {
				t = "(" + strings.TrimSuffix(strings.TrimPrefix(t, "("), ")") + ")"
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

// debianCopyright is the copyright file of a package of component: a
// paragraph for the component's own code, from its LICENSE, then one for
// the entries used, those of one licence and one text in one paragraph:
// the files they cover, their copyright (as their texts state it, else
// the registry's), their licence, and the text in full.
func (r repository) debianCopyright(component string, reg registry, used map[string]use) ([]byte, error) {
	license := path.Join(component, "LICENSE")
	data, err := fs.ReadFile(r.tree, license)
	if err != nil {
		return nil, err
	}
	body, holders := licenceText(data)
	if len(holders) == 0 {
		return nil, fmt.Errorf("%s states no copyright", license)
	}
	paragraphs, err := licenceParagraphs(reg, used)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\nUpstream-Name: lys-%s\nSource: https://%s/tree/main/%s\n",
		component, r.module, component)
	writeParagraph(&b, []string{"*"}, "", paragraph{holders: holders, spdx: ownLicense, body: body})
	for _, p := range paragraphs {
		files := make([]string, len(p.keys))
		for i, k := range p.keys {
			files[i] = k + "/*"
			if e := reg.Licenses[k]; e.xml != "" {
				files[i] = e.xml
			}
		}
		comment := ""
		if slices.Contains(p.keys, "std") {
			comment = "std is Go's standard library, compiled into every binary."
		}
		writeParagraph(&b, files, comment, *p)
	}
	return b.Bytes(), nil
}

func writeParagraph(b *bytes.Buffer, files []string, comment string, p paragraph) {
	fmt.Fprintf(b, "\nFiles: %s\nCopyright: %s\n", strings.Join(files, "\n "), strings.Join(p.holders, "\n "))
	if comment != "" {
		fmt.Fprintf(b, "Comment: %s\n", comment)
	}
	fmt.Fprintf(b, "License: %s\n%s", debianExpression(p.spdx), p.body)
}

// licenceText is a licence's text as the body of a Debian copyright
// paragraph's License field, and the lines of it that state a copyright.
func licenceText(data []byte) (body string, holders []string) {
	var b strings.Builder
	for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
		line = strings.TrimRight(line, " \t\r")
		if copyrightLine.MatchString(line) && !slices.Contains(holders, strings.TrimSpace(line)) {
			holders = append(holders, strings.TrimSpace(line))
		}
		if line == "" {
			line = "."
		}
		b.WriteString(" " + line + "\n")
	}
	return b.String(), holders
}

func licenceParagraphs(reg registry, used map[string]use) ([]*paragraph, error) {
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
			data, err := fs.ReadFile(u.texts, t)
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
			text, stated := licenceText(data)
			body.WriteString(text)
			for _, h := range stated {
				if !slices.Contains(holders, h) {
					holders = append(holders, h)
				}
			}
		}
		if len(holders) == 0 {
			if e.Copyright == "" {
				return nil, fmt.Errorf("%s states no copyright: give one in %s", key, registryFile)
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
	return paragraphs, nil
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
func (r repository) checkTree(reg registry) error {
	var errs []error
	listed := map[string]bool{}
	for key, e := range reg.Licenses {
		if key != "std" && !strings.HasPrefix(key, r.module+"/") {
			continue
		}
		for _, t := range e.Texts {
			listed[t] = true
			if _, err := fs.Stat(r.tree, t); err != nil {
				errs = append(errs, fmt.Errorf("%s names %s: %w", key, t, err))
			}
		}
	}
	tracked, err := r.tools.Tracked()
	if err != nil {
		return err
	}
	dirs := map[string]bool{}
	for _, p := range tracked {
		if strings.Contains("/"+p, "/testdata/") || strings.HasPrefix(p, "docs/") {
			continue
		}
		if _, err := fs.Stat(r.tree, p); errors.Is(err, fs.ErrNotExist) {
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
			errs = append(errs, fmt.Errorf("the licence file %s is in no entry of %s", p, registryFile))
		}
	}
	for _, d := range sortedKeys(dirs) {
		if _, ok := reg.Licenses[r.module+"/"+d]; !ok {
			errs = append(errs, fmt.Errorf("the third-party directory %s has no licence in %s", d, registryFile))
		}
	}
	return errors.Join(errs...)
}
