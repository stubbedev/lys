package html

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/stubbedev/lys/lib/plist"
)

// isBinaryPropertyList reports the head of a binary property list, which
// a web archive and a binary .webloc file are.
func isBinaryPropertyList(b []byte) bool { return bytes.HasPrefix(b, []byte("bplist00")) }

// openPropertyList reads a binary property list: a Safari web archive,
// or a link (.webloc) to its URL.
func openPropertyList(r io.ReaderAt, size int64) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	v, err := plist.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	root, _ := v.(map[string]any)
	switch {
	case root["WebMainResource"] != nil:
		return openWebArchive(root)
	case root["URL"] != nil:
		return weblocLink(root)
	}
	return nil, fmt.Errorf("%w: a property list that is neither a web archive nor a link", ErrUnsupported)
}

// openXMLPropertyList reads an XML property list: a link (.webloc) to its
// URL, or, being text, any other as its text.
func openXMLPropertyList(r io.ReaderAt, size int64) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	v, err := plist.ParseXML(b)
	if root, ok := v.(map[string]any); err == nil && ok && root["URL"] != nil {
		return weblocLink(root)
	}
	return openText(r, size)
}

// weblocLink is the link a .webloc file's dictionary holds at URL.
func weblocLink(root map[string]any) (*Document, error) {
	target, ok := root["URL"].(string)
	if !ok {
		return nil, fmt.Errorf("%w: a link whose URL is %T", ErrInvalid, root["URL"])
	}
	return linkDocument("", target)
}

// iniHeads are the first sections of the INI files that are links: a
// Windows Internet shortcut (.url) and a freedesktop.org desktop entry
// (.desktop).
const (
	internetShortcut = "InternetShortcut"
	desktopEntry     = "Desktop Entry"
)

// bom is the byte order mark a UTF-8 file may begin with.
var bom = []byte("\xef\xbb\xbf")

// iniSection is the section an INI file begins with, after blank lines
// and comments, "" for a file that begins with none.
func iniSection(head []byte) string {
	for line := range strings.Lines(string(bytes.TrimPrefix(head, bom))) {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			return line[1 : len(line)-1]
		default:
			return ""
		}
	}
	return ""
}

// isLinkFile reports the head of an INI file that may be a link: an
// Internet shortcut, or a desktop entry, a link where its Type says.
func isLinkFile(head []byte) bool {
	s := iniSection(head)
	return strings.EqualFold(s, internetShortcut) || s == desktopEntry
}

// iniKeys are the keys and values of an INI file's section named
// section, by their keys as written, the first of a key kept.
func iniKeys(b []byte, section string) map[string]string {
	keys := map[string]string{}
	in := false
	sc := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(b, bom)))
	sc.Buffer(nil, maxPartBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
		case strings.HasPrefix(line, "["):
			in = strings.EqualFold(strings.TrimSuffix(line[1:], "]"), section)
		case in:
			if k, v, ok := strings.Cut(line, "="); ok {
				k = strings.TrimSpace(k)
				if _, had := keys[k]; !had {
					keys[k] = strings.TrimSpace(v)
				}
			}
		}
	}
	return keys
}

// openLinkFile reads an INI file that may be a link: an Internet
// shortcut to its URL, or a desktop entry of the Link type to its URL,
// named by its Name in the reader's language (o); any other desktop
// entry, being text, as its text.
func openLinkFile(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(iniSection(b), internetShortcut) {
		return linkDocument("", iniKeys(b, internetShortcut)["URL"])
	}
	entry := iniKeys(b, desktopEntry)
	if entry["Type"] != "Link" {
		return openText(r, size)
	}
	names := map[string]string{}
	for k, v := range entry {
		if locale, ok := strings.CutPrefix(k, "Name["); ok && strings.HasSuffix(locale, "]") {
			names[strings.TrimSuffix(locale, "]")] = v
		}
	}
	return linkDocument(o.Words.Localized(entry["Name"], names), entry["URL"])
}

// linkDocument is a link file's page: its name, where it has one, over
// its target, a link to it. A target that is no absolute URL is
// invalid.
func linkDocument(name, target string) (*Document, error) {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Scheme == "" {
		return nil, fmt.Errorf("%w: a link to %q, which is no URL", ErrInvalid, target)
	}
	target = u.String()
	title := strings.TrimSpace(name)
	if title == "" {
		title = target
	}
	page := []byte(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + xhtml.EscapeString(title) + `</title></head><body><div style="` + mailBox + `">` +
		`<div style="font-size:17px;font-weight:bold;margin-bottom:6px">` + xhtml.EscapeString(title) + `</div>` +
		`<a href="` + xhtml.EscapeString(target) + `">` + xhtml.EscapeString(target) + `</a></div></body></html>`)
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindLink, spine: []Item{item}, manifest: []Item{item}}
	d.meta.Title = title
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}
