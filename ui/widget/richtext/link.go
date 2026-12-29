package richtext

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/lib/urischeme"
)

// linkKind is how a link is written: with its address, by the name of the
// note it leads to, or as a picture among text.
type linkKind uint8

const (
	addressLink linkKind = iota
	noteLink
	pictureLink
)

// Link is where a run of text links to: an address, a note by its name, or
// the picture the run stands for. The zero Link is no link.
type Link struct {
	target, title string
	kind          linkKind
}

// ErrLink is a link refused: not a web or mail address, or one no Markdown
// writes.
var ErrLink = errors.New("not a web or mail address")

var linkSchemes = []string{"http", "https", "mailto"}

// ParseLink reads s as a link: an http, https or mailto URL, a bare
// mail address (a mailto link), or a bare host and path (an https
// link).
func ParseLink(s string) (Link, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsFunc(s, unicode.IsControl) {
		return Link{}, fmt.Errorf("the link %q: %w", s, ErrLink)
	}
	if u, err := url.Parse(s); err == nil && u.Scheme != "" {
		scheme := strings.ToLower(u.Scheme)
		switch {
		case !slices.Contains(linkSchemes, scheme):
			return Link{}, fmt.Errorf("the link %q: the scheme %q: %w", s, u.Scheme, ErrLink)
		case scheme == "mailto" && u.Opaque == "":
			return Link{}, fmt.Errorf("the link %q: no address: %w", s, ErrLink)
		case scheme != "mailto" && u.Host == "":
			return Link{}, fmt.Errorf("the link %q: no host: %w", s, ErrLink)
		}
		u.Scheme = scheme
		return Link{target: u.String()}, nil
	}
	if a, err := mail.ParseAddress(s); err == nil && a.Address == s {
		return Link{target: urischeme.Mailto + s}, nil
	}
	host, _, _ := strings.Cut(s, "/")
	if !strings.Contains(host, ".") || strings.ContainsAny(host, "@:") {
		return Link{}, fmt.Errorf("the link %q: %w", s, ErrLink)
	}
	return ParseLink(urischeme.HTTPS + s)
}

// LinkTo is a link to target as it is written, a path beside the document
// or an application's own address: what a document of the user's own may
// link to, and a page from elsewhere may not.
func LinkTo(target string) (Link, error) {
	if target == "" || strings.TrimSpace(target) != target || strings.ContainsFunc(target, unwritable) {
		return Link{}, fmt.Errorf("the link to %q: %w", target, ErrLink)
	}
	return Link{target: target}, nil
}

// unwritable reports a rune no link of a Markdown document holds.
func unwritable(r rune) bool { return unicode.IsControl(r) || r == LineBreak }

// noteBanned are the characters a note's name holds none of in a link.
const noteBanned = "[]|"

// NoteLink is a link to the note named name, written as [[name]].
func NoteLink(name string) (Link, error) {
	l, err := LinkTo(name)
	if err != nil || strings.ContainsAny(name, noteBanned) {
		return Link{}, fmt.Errorf("the link to the note %q: %w", name, ErrLink)
	}
	l.kind = noteLink
	return l, nil
}

// String is the link's address, or the name of the note it leads to, ""
// for none.
func (l Link) String() string { return l.target }

// Note is the name of the note the link leads to, false for any other.
func (l Link) Note() (string, bool) { return l.target, l.kind == noteLink }

// Picture is the address of the picture among text the run stands for, false
// for any other link.
func (l Link) Picture() (string, bool) { return l.target, l.kind == pictureLink }

// IsZero reports no link.
func (l Link) IsZero() bool { return l.target == "" }

// web reports whether the link is one a page may hold: to a web or mail
// address.
func (l Link) web() bool { return l.kind == addressLink && IsWeb(l.target) }

// IsWeb reports the whole address of something on the web or of mail.
func IsWeb(target string) bool {
	whole, err := ParseLink(target)
	return err == nil && whole.target == target
}

// Shown is the text of a link inserted without any: its address, a mail
// address without its scheme.
func (l Link) Shown() string {
	if addr, ok := strings.CutPrefix(l.target, urischeme.Mailto); ok {
		return addr
	}
	return l.target
}
