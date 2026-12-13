package main

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/ci/internal/gograph"
	"github.com/stubbedev/lys/ci/internal/nix"
)

var (
	execKey        = regexp.MustCompile(`^Exec[A-Za-z]*$`)
	getExeNamed    = regexp.MustCompile(`getExe'\s+[^\s()]+\s+"([^"]+)"`)
	pathOption     = regexp.MustCompile(`--(?:suffix|prefix)\s+PATH\s+:\s+(.*?)\s*\\?$`)
	unitExecLine   = regexp.MustCompile(`^\s*(Exec[A-Za-z]*)=(.*)$`)
	placeholder    = regexp.MustCompile(`^@([A-Za-z0-9_]+)@(?:\s|$)`)
	unitFileSuffix = []string{".service", ".service.in"}
)

func packagingSites(fsys fs.FS, nixFiles []*nix.File, lys map[string]bool) ([]site[packagingKey], error) {
	var sites []site[packagingKey]
	add := func(file string, line int, what, program string) {
		if lys[program] {
			return
		}
		sites = append(sites, site[packagingKey]{at: position{file, line}, what: what, key: packagingKey{file, program}})
	}
	for _, f := range nixFiles {
		if err := nixSites(f, add); err != nil {
			return nil, err
		}
	}
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name != "." && gograph.SkippedDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isUnitFile(name) {
			return nil
		}
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		unitSites(name, src, add)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk the unit files: %w", err)
	}
	return sites, nil
}

func isUnitFile(name string) bool {
	for _, suffix := range unitFileSuffix {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

type addSite func(file string, line int, what, program string)

func nixSites(f *nix.File, add addSite) error {
	bindings, err := f.Bindings()
	if err != nil {
		return err
	}
	for _, b := range bindings {
		last := b.Key[strings.LastIndexByte(b.Key, '.')+1:]
		value := f.Text(b.ValueStart, b.ValueEnd)
		switch {
		case last == "systemPackages" || b.Key == "home.packages" || strings.HasSuffix(b.Key, ".home.packages"):
			add(f.Path, f.Line(b.At), b.Key+" installs", value)
		case last == "path" && strings.HasPrefix(value, "["):
			add(f.Path, f.Line(b.At), "a unit's path adds", value)
		case execKey.MatchString(last):
			add(f.Path, f.Line(b.At), last+" runs", execProgram(f, b))
		}
	}
	for i := range len(f.Src) {
		if !f.Code(i) || !f.WordStart(i) || f.Word(i) != "makeBinPath" {
			continue
		}
		open := f.SkipSpace(i + len("makeBinPath"))
		if open >= len(f.Src) || f.Src[open] != '[' {
			return fmt.Errorf("%s:%d: makeBinPath takes no literal list", f.Path, f.Line(i))
		}
		end, err := f.ExpressionEnd(open + 1)
		if err != nil {
			return err
		}
		add(f.Path, f.Line(i), "makeBinPath puts on PATH", f.Text(open+1, end))
	}
	for _, s := range f.OuterStrings() {
		stringSites(f, s, add)
	}
	return nil
}

func execProgram(f *nix.File, b nix.Binding) string {
	raw := f.Src[b.ValueStart:b.ValueEnd]
	if m := getExeNamed.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	for _, s := range f.OuterStrings() {
		if s.Start < b.ValueStart || s.End > b.ValueEnd {
			continue
		}
		if head := commandHead(string(f.Src[s.Start:s.End])); head != "" {
			return head
		}
	}
	return f.Text(b.ValueStart, b.ValueEnd)
}

func stringSites(f *nix.File, s nix.Span, add addSite) {
	offset := s.Start
	for line := range strings.Lines(string(f.Src[s.Start:s.End])) {
		text := strings.TrimRight(line, "\r\n")
		at := f.Line(offset)
		offset += len(line)
		if m := unitExecLine.FindStringSubmatch(text); m != nil {
			if head := commandHead(m[2]); head != "" {
				add(f.Path, at, m[1]+" runs", head)
			}
			continue
		}
		if m := pathOption.FindStringSubmatch(text); m != nil && !strings.Contains(m[1], "makeBinPath") {
			add(f.Path, at, "a wrapper's PATH adds", m[1])
		}
	}
}

func unitSites(file string, src []byte, add addSite) {
	line := 0
	for text := range strings.Lines(string(src)) {
		line++
		m := unitExecLine.FindStringSubmatch(strings.TrimRight(text, "\r\n"))
		if m == nil {
			continue
		}
		if head := commandHead(m[2]); head != "" {
			add(file, line, m[1]+" runs", head)
		}
	}
}

func commandHead(command string) string {
	command = strings.TrimLeft(strings.TrimSpace(command), "-:+!|")
	if m := placeholder.FindStringSubmatch(command); m != nil {
		return strings.ReplaceAll(m[1], "_", "-")
	}
	command = strings.TrimPrefix(command, "@")
	depth := 0
	end := 0
	for end < len(command) {
		switch {
		case strings.HasPrefix(command[end:], "${"):
			depth++
			end += 2
			continue
		case command[end] == '}' && depth > 0:
			depth--
		case depth == 0 && strings.IndexByte(" \t\n\"", command[end]) >= 0:
			return baseProgram(command[:end])
		}
		end++
	}
	return baseProgram(command[:end])
}

func baseProgram(word string) string {
	slash := strings.LastIndexByte(word, '/')
	if slash < 0 || slash == len(word)-1 || strings.ContainsAny(word[slash:], "{}") {
		return word
	}
	return word[slash+1:]
}
