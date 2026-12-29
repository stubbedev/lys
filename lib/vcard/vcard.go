// Package vcard reads, changes and writes contacts: vCard files (RFC 6350,
// and 3.0's RFC 2426; it reads 2.1 too). A Card keeps every property it was
// read with, known or not, and one written unchanged is what was read.
package vcard

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/lib/contentline"
)

// Is reports the head of a vCard file: its first line begins its first card.
func Is(b []byte) bool { return contentline.Begins(b, compCard) }

// Version is the version of vCard a card is written in.
type Version string

// The versions. A new card that names none is of V3, which every server and
// address book takes; one of V2 is only ever read, and changed as such.
const (
	V2 Version = "2.1"
	V3 Version = "3.0"
	V4 Version = "4.0"
)

// Kind is what a card is of, "" for a person.
type Kind string

// The kinds.
const (
	Individual   Kind = "individual"
	Group        Kind = "group"
	Organization Kind = "org"
	Location     Kind = "location"
)

// Name is a person's name in its parts.
type Name struct{ Family, Given, Additional, Prefix, Suffix string }

// String is the name as it is said, its prefix first.
func (n Name) String() string {
	return strings.Join(slices.DeleteFunc([]string{n.Prefix, n.Given, n.Additional, n.Family, n.Suffix}, isEmpty), " ")
}

func isEmpty(s string) bool { return s == "" }

func (n Name) parts() []string { return []string{n.Family, n.Given, n.Additional, n.Prefix, n.Suffix} }

func nameOf(value string) Name {
	var p [5]string
	copy(p[:], structured(value))
	return Name{p[0], p[1], p[2], p[3], p[4]}
}

// Card is a contact. What it does not tell is zero.
type Card struct {
	// Version is what it is written in, which one that was read keeps.
	Version Version
	UID     string
	Kind    Kind

	// FullName is the name as the card has it written; DisplayName is for
	// one that may have none.
	FullName     string
	Name         Name
	Nicknames    []string
	Organization string
	// Units are the parts of the organisation, the larger first.
	Units []string
	Title string

	Emails, Phones, Links []Field
	Handles               []Handle
	Addresses             []Address

	Birthday, Anniversary Date
	Photo                 Photo
	Note                  string
	Categories            []string

	// Members are the UIDs of the cards of a group, or the URIs of those that
	// have none.
	Members  []string
	Modified time.Time

	// Err is contentline.ErrUnclosed for a card its file ends within.
	Err error

	from *contentline.Component
}

// DisplayName is what to call the card: its name, or else its first address or
// its organisation, "" for one of none.
func (c Card) DisplayName() string {
	for _, name := range []string{c.FullName, c.Name.String()} {
		if name != "" {
			return name
		}
	}
	if len(c.Emails) > 0 {
		return c.Emails[0].Value
	}
	return c.Organization
}

// uidScheme is what a card's UID begins with where it is a URI, as some write
// it.
const uidScheme = "urn:uuid:"

// Includes reports whether the group c has d among its members.
func (c Card) Includes(d Card) bool {
	uid := withoutScheme(d.UID, uidScheme)
	return uid != "" && slices.ContainsFunc(c.Members, func(m string) bool { return strings.EqualFold(withoutScheme(m, uidScheme), uid) })
}

// File is a file of cards, in order.
type File struct {
	Cards []Card

	data []byte
}

// ReadFile reads a file.
func ReadFile(b []byte) (File, error) {
	root, faults, err := contentline.ParseKept(b)
	if err != nil {
		return File{}, fmt.Errorf("vcard: %w", err)
	}
	unclosed := map[*contentline.Component]error{}
	for _, f := range faults {
		if errors.Is(f.Err, contentline.ErrUnclosed) {
			unclosed[f.In] = f.Err
		}
	}
	comps := root.Named(compCard)
	f := File{Cards: make([]Card, len(comps)), data: b}
	for i, c := range comps {
		f.Cards[i] = cardOf(c)
		f.Cards[i].Err = unclosed[c]
	}
	return f, nil
}

// Read reads the cards of a file, in order.
func Read(b []byte) ([]Card, error) {
	f, err := ReadFile(b)
	return f.Cards, err
}

// With is the file with c for its card at i, and all else as it was.
func (f File) With(i int, c Card) ([]byte, error) {
	if f.Cards[i].from == c.from && c.unchanged() {
		return f.data, nil
	}
	b, err := Encode(c)
	if err != nil {
		return nil, err
	}
	if _, to := f.Cards[i].from.Span(); !bytes.HasSuffix(f.data[:to], []byte("\n")) {
		b = bytes.TrimRight(b, "\r\n")
	}
	return f.instead(i, b), nil
}

// Without is the file without its card at i.
func (f File) Without(i int) []byte { return f.instead(i, nil) }

func (f File) instead(i int, b []byte) []byte {
	at, to := f.Cards[i].from.Span()
	return slices.Concat(f.data[:at], b, f.data[to:])
}

// cardOf reads a VCARD, which it keeps.
func cardOf(from *contentline.Component) Card {
	c := decoded(from)
	text := func(name string) string {
		l, _ := c.Prop(name)
		return textOf(l)
	}
	card := Card{
		Version: V3, UID: text(propUID), Kind: Kind(strings.ToLower(text(kindProperty(c)))), FullName: text(propFullName),
		Title: text(propTitle), Note: text(propNote), Nicknames: listed(c, propNickname), Categories: listed(c, contentline.PropCategories),
		Emails: fields(c, emails()), Phones: fields(c, phones()), Links: fields(c, links()), from: from,
	}
	if v := Version(text(contentline.PropVersion)); v == V2 || v == V4 {
		card.Version = v
	}
	if l, ok := c.Prop(propName); ok {
		card.Name = nameOf(l.Value)
	}
	if l, ok := c.Prop(propOrganization); ok {
		parts := structured(l.Value)
		card.Organization = parts[0]
		card.Units = trimEmpty(parts[1:])
	}
	list, _ := details(c, handles())
	for _, d := range list {
		card.Handles = append(card.Handles, Handle{d.service, d.value, d.tag})
	}
	list, _ = details(c, addresses())
	for _, d := range list {
		p := addressOf(d.value)
		card.Addresses = append(card.Addresses, Address{p[0], p[1], p[2], p[3], p[4], p[5], p[6], d.tag})
	}
	if l, ok := c.Prop(propBirthday); ok {
		card.Birthday = dateOf(l)
	}
	if i := anniversaryLine(c); i >= 0 {
		card.Anniversary = dateOf(c.Lines[i])
	}
	if l, ok := c.Prop(propPhoto); ok {
		card.Photo = photoOf(l)
	}
	for _, name := range [...]string{propMember, propAppleMember} {
		for _, l := range c.All(name) {
			if m := withoutScheme(textOf(l), uidScheme); m != "" {
				card.Members = append(card.Members, m)
			}
		}
	}
	card.Modified = moment(text(propModified))
	return card
}

// textOf is the text of a decoded line.
func textOf(l contentline.Line) string { return strings.TrimSpace(contentline.Text(l.Value)) }

// structured is the parts of a structured value.
func structured(value string) []string {
	parts := contentline.Split(value, ';')
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

func trimEmpty(parts []string) []string {
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	if len(parts) == 0 {
		return nil
	}
	return parts
}

// listed is what c's lines named name list.
func listed(c *contentline.Component, name string) []string {
	var out []string
	for _, l := range c.All(name) {
		for _, text := range contentline.Split(l.Value, ',') {
			if text = strings.TrimSpace(text); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

func fields(c *contentline.Component, k kind) []Field {
	list, _ := details(c, k)
	var out []Field
	for _, d := range list {
		out = append(out, Field{d.value, d.tag})
	}
	return out
}

func kindProperty(c *contentline.Component) string {
	return propertyOf(c, propKind, propAppleKind)
}

// propertyOf is own, or stand, that stands for it in version 3, whichever c
// has, or else its version.
func propertyOf(c *contentline.Component, own, stand string) string {
	if _, ok := c.Prop(own); ok {
		return own
	}
	if _, ok := c.Prop(stand); !ok && c.Text(contentline.PropVersion) == string(V4) {
		return own
	}
	return stand
}

// anniversaryLine is where c's anniversary is in its lines, -1 for nowhere.
func anniversaryLine(c *contentline.Component) int {
	return slices.IndexFunc(c.Lines, func(l contentline.Line) bool {
		switch l.Name {
		case propAnniversary, propXAnniversary, propEvolutionAnnual:
			return true
		case propAppleDate:
			return strings.EqualFold(labelOf(c, l.Group), appleAnniversary)
		}
		return false
	})
}

// moment reads when a card changed, the zero Time where it does not say.
func moment(text string) time.Time {
	for _, layout := range [...]string{contentline.StampLayout, time.RFC3339, contentline.DateTimeLayout + "Z0700", time.DateOnly} {
		if t, err := time.Parse(layout, text); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// decoded is c with its values as version 3 and 4 have them: 2.1's
// quoted-printable undone, and in UTF-8. It is c itself where they are.
func decoded(c *contentline.Component) *contentline.Component {
	if !slices.ContainsFunc(c.Lines, encoded) {
		return c
	}
	c = c.Clone()
	for i, l := range c.Lines {
		if encoded(l) {
			c.Lines[i] = decodedLine(l)
		}
	}
	return c
}

func encoded(l contentline.Line) bool { return l.QuotedPrintable() || l.Param(paramCharset) != "" }

// decodedLine is l decoded, or as it is where what it says of its encoding is
// not so. Unless it is changed it is still written as it was.
func decodedLine(l contentline.Line) contentline.Line {
	value, plain := []byte(l.Value), l.WithParam(paramCharset)
	if l.QuotedPrintable() {
		var err error
		if value, err = io.ReadAll(quotedprintable.NewReader(strings.NewReader(l.Value))); err != nil {
			return l
		}
		plain = plain.WithParam(contentline.ParamEncoding)
	}
	if charset := l.Param(paramCharset); charset != "" {
		enc, err := htmlindex.Get(charset)
		if err != nil {
			return l
		}
		if value, err = enc.NewDecoder().Bytes(value); err != nil {
			return l
		}
	}
	plain.Value = strings.NewReplacer("\r\n", `\n`, "\n", `\n`).Replace(string(value))
	return l.Reads(plain)
}

// encodedLine is l as version 2.1 has it: what is no plain ASCII or has a line
// break in it quoted-printable, and each type for itself.
func encodedLine(l contentline.Line) contentline.Line {
	if l.Base64() {
		l = l.WithParam(contentline.ParamEncoding, valueBase64)
	}
	if strings.EqualFold(l.Param(contentline.ParamValue), valueURI) {
		l = l.WithParam(contentline.ParamValue, valueURL)
	}
	var params []contentline.Param
	for _, p := range l.Params {
		for _, v := range p.Values {
			params = append(params, contentline.Param{Name: p.Name, Values: []string{v}})
		}
	}
	l.Params = params
	if !strings.Contains(l.Value, `\n`) && !strings.ContainsFunc(l.Value, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return l
	}
	var value strings.Builder
	text := strings.NewReplacer(`\\`, `\\`, `\n`, "\r\n").Replace(l.Value)
	for i := range len(text) {
		if b := text[i]; b < ' ' || b == '=' || b >= 0x7f {
			fmt.Fprintf(&value, "=%02X", b)
		} else {
			value.WriteByte(b)
		}
	}
	l.Value = value.String()
	return l.WithParam(paramCharset, charsetUTF8).WithParam(contentline.ParamEncoding, contentline.QuotedPrintable)
}

// ErrCard is a card that cannot be written.
var ErrCard = errors.New("no card")

func (c *Card) check() error {
	refused := func(why string) error { return fmt.Errorf("%w: %q: %s", ErrCard, c.UID, why) }
	switch {
	case c.Err != nil:
		return fmt.Errorf("%w: %q: %w", ErrCard, c.UID, c.Err)
	case c.DisplayName() == "":
		return refused("it has no name")
	case c.from != nil && c.Version != cardOf(c.from).Version:
		return refused("it was read in another version than " + string(c.Version))
	case c.from == nil && c.Version != "" && c.Version != V3 && c.Version != V4:
		return refused("version " + string(c.Version))
	case len(c.Members) > 0 && c.Kind != Group:
		return refused("it has members and is no group")
	case !c.Birthday.valid() || !c.Anniversary.valid():
		return refused("a date no calendar has")
	}
	return nil
}

// Encode is a file of cards.
func Encode(cards ...Card) ([]byte, error) {
	var out []byte
	for _, c := range cards {
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, "\r\n"...)
		}
		if c.Err != nil || !c.unchanged() {
			if err := c.check(); err != nil {
				return nil, fmt.Errorf("vcard: %w", err)
			}
		}
		out = c.written().Append(out)
	}
	return out, nil
}

// unchanged reports a card as it was read.
func (c *Card) unchanged() bool {
	if c.from == nil {
		return false
	}
	was := cardOf(c.from)
	was.Err = c.Err
	return reflect.DeepEqual(*c, was)
}

// written is the card as a component: the one it was read from, changed only
// where the card differs from it.
func (c *Card) written() *contentline.Component {
	if c.unchanged() {
		return c.from
	}
	version := c.Version
	if version == "" {
		version = V3
	}
	was := Card{}
	out := &contentline.Component{Name: compCard, Lines: []contentline.Line{{Name: contentline.PropVersion, Value: string(version)}}}
	if c.from != nil {
		was, out = cardOf(c.from), decoded(c.from).Clone()
	}
	for _, p := range [...]struct{ name, was, now string }{
		{propUID, was.UID, c.UID},
		{kindProperty(out), string(was.Kind), string(c.Kind)},
		{propFullName, was.FullName, c.DisplayName()},
		{propTitle, was.Title, c.Title},
		{propNote, was.Note, c.Note},
	} {
		if p.now != p.was {
			out.SetText(p.name, p.now)
		}
	}
	c.writeNames(out, was, version)
	kinds := [...]struct {
		kind kind
		now  []detail
	}{
		{emails(), fieldDetails(c.Emails)},
		{phones(), fieldDetails(c.Phones)},
		{links(), fieldDetails(c.Links)},
		{handles(), c.handleDetails()},
		{addresses(), c.addressDetails()},
	}
	for _, k := range kinds {
		k.kind.replace(out, k.now, version)
	}
	c.writeDates(out, was, version)
	if c.Photo != was.Photo {
		out.Set(propPhoto)
		if !c.Photo.IsZero() {
			out.Set(propPhoto, c.Photo.line(version))
		}
	}
	if !slices.Equal(c.Members, was.Members) {
		c.writeMembers(out)
	}
	if !c.Modified.Equal(was.Modified) {
		modified := ""
		if !c.Modified.IsZero() {
			modified = c.Modified.UTC().Format(contentline.StampLayout)
		}
		out.SetValue(propModified, modified)
	}
	if version == V2 {
		for i, l := range out.Lines {
			if _, kept := l.Original(); !kept {
				out.Lines[i] = encodedLine(l)
			}
		}
	}
	return out
}

// Modern is the card as version 3 has it where it is of 2.1, which no server
// takes, or else as it is.
func (c Card) Modern() Card {
	if c.Version != V2 || c.from == nil {
		return c
	}
	from := decoded(c.from).Clone()
	from.SetValue(contentline.PropVersion, string(V3))
	for i, l := range from.Lines {
		if l.Base64() {
			l = l.WithParam(contentline.ParamEncoding, valueBinary)
		}
		from.Lines[i] = contentline.Line{Group: l.Group, Name: l.Name, Params: l.Params, Value: l.Value}
	}
	if _, ok := from.Prop(propName); !ok {
		from.SetValue(propName, contentline.Join(c.Name.parts(), ';'))
	}
	modern := c
	modern.Version, modern.from = V3, from
	return modern
}

// writeNames writes the card's names in their parts, and what it lists.
func (c *Card) writeNames(out *contentline.Component, was Card, version Version) {
	parts := func(name string, values []string) {
		l, _ := out.Prop(name)
		l.Name, l.Value = name, contentline.Join(values, ';')
		out.Set(name, l.WithParam(paramSortAs))
	}
	_, hasName := out.Prop(propName)
	if c.Name != was.Name || !hasName && version != V4 {
		parts(propName, c.Name.parts())
	}
	if c.Organization != was.Organization || !slices.Equal(c.Units, was.Units) {
		if c.Organization == "" && len(c.Units) == 0 {
			out.Set(propOrganization)
		} else {
			parts(propOrganization, append([]string{c.Organization}, c.Units...))
		}
	}
	for _, p := range [...]struct {
		name     string
		was, now []string
	}{{propNickname, was.Nicknames, c.Nicknames}, {contentline.PropCategories, was.Categories, c.Categories}} {
		if slices.Equal(p.was, p.now) {
			continue
		}
		l, _ := out.Prop(p.name)
		l.Name, l.Value = p.name, contentline.Join(p.now, ',')
		if len(p.now) == 0 {
			out.Set(p.name)
			continue
		}
		out.Set(p.name, l)
	}
}

func fieldDetails(list []Field) []detail {
	out := make([]detail, len(list))
	for i, f := range list {
		out[i] = detail{value: f.Value, tag: f.Tag}
	}
	return out
}

func (c *Card) handleDetails() []detail {
	out := make([]detail, len(c.Handles))
	for i, h := range c.Handles {
		out[i] = detail{h.Service, h.Name, h.Tag}
	}
	return out
}

func (c *Card) addressDetails() []detail {
	out := make([]detail, len(c.Addresses))
	for i, a := range c.Addresses {
		parts := a.parts()
		out[i] = detail{value: contentline.Join(parts[:], ';'), tag: a.Tag}
	}
	return out
}

func (c *Card) writeDates(out *contentline.Component, was Card, version Version) {
	if c.Birthday != was.Birthday {
		l, _ := out.Prop(propBirthday)
		l.Name = propBirthday
		if c.Birthday.IsZero() {
			out.Set(propBirthday)
		} else {
			out.Set(propBirthday, c.Birthday.line(l, version))
		}
	}
	if c.Anniversary == was.Anniversary {
		return
	}
	at := anniversaryLine(out)
	switch {
	case at >= 0 && c.Anniversary.IsZero():
		group := out.Lines[at].Group
		out.Lines = slices.Delete(out.Lines, at, at+1)
		forgetGroup(out, group)
	case at >= 0:
		out.Lines[at] = c.Anniversary.line(out.Lines[at], version)
	case version == V4:
		out.Set(propAnniversary, c.Anniversary.line(contentline.Line{Name: propAnniversary}, version))
	default:
		out.Lines = append(out.Lines, c.Anniversary.line(contentline.Line{Name: propAppleDate}, version))
		setLabel(out, len(out.Lines)-1, appleLabelHead+appleAnniversary+appleLabelTail)
	}
}

func (c *Card) writeMembers(out *contentline.Component) {
	name := propertyOf(out, propMember, propAppleMember)
	lines := make([]contentline.Line, len(c.Members))
	for i, m := range c.Members {
		if !strings.Contains(m, ":") {
			m = uidScheme + m
		}
		lines[i] = contentline.Line{Name: name, Value: uriValue(m)}
	}
	out.Set(propMember)
	out.Set(propAppleMember)
	out.Set(name, lines...)
}
