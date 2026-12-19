package onehtml

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	u8 "unicode/utf8"
)

// The saved form of edits: a JSON envelope that names what to change durably
// enough to replay it on another copy of a page or stylesheet. This file
// reads and writes the envelope; resolving targets and replay are in
// replay.go.

// ErrEditFormat is matched by [errors.Is] for every [*FormatError].
var ErrEditFormat = errors.New("onehtml: invalid edit file")

// FormatError reports an edit envelope the reader refuses: it is not JSON,
// has the wrong format or version, has trailing text, has an edit that is not
// an object, or exceeds a limit. It matches [ErrEditFormat], and also
// [ErrLimit] when a limit of [EditLimits] was exceeded.
type FormatError struct {
	// Message says what is wrong.
	Message string
	// Offset is the byte offset in the envelope where the problem was found,
	// or -1 when it is not at one place (a missing member, a limit on a total).
	Offset int

	limit bool
}

// Error describes the problem.
func (e *FormatError) Error() string { return "onehtml: edit file: " + e.Message }

// Is reports a match with [ErrEditFormat], and with [ErrLimit] for a limit.
func (e *FormatError) Is(target error) bool {
	return target == ErrEditFormat || (target == ErrLimit && e.limit)
}

func syntaxErr(format string, args ...any) error {
	return &FormatError{Message: fmt.Sprintf(format, args...), Offset: -1}
}

func limitErr(format string, args ...any) error {
	return &FormatError{Message: fmt.Sprintf(format, args...), Offset: -1, limit: true}
}

// at sets the offset of an error made by syntaxErr or limitErr.
func at(err error, off int) error {
	if fe, ok := err.(*FormatError); ok {
		fe.Offset = off
	}
	return err
}

// EditFileOption configures [ReadEditFile].
type EditFileOption func(*editFileConfig)

type editFileConfig struct{ limits EditLimits }

// WithEditLimits replaces the default limits of [ReadEditFile].
func WithEditLimits(l EditLimits) EditFileOption {
	return func(c *editFileConfig) { c.limits = l }
}

// EditLimits bound what [ReadEditFile] accepts. A zero field selects the
// default; a negative field removes the limit.
type EditLimits struct {
	// MaxBytes is the largest envelope in bytes. Default 32 MiB.
	MaxBytes int
	// MaxDepth is the deepest JSON nesting. Default 32.
	MaxDepth int
	// MaxEdits is the most edits in one envelope. Default 100,000.
	MaxEdits int
	// MaxString is the longest string in bytes. Default 16 MiB.
	MaxString int
	// MaxMeta is the most bytes of meta per edit; the total for the
	// envelope may be 256 times as much. Default 64 KiB.
	MaxMeta int
	// MaxAttrs is the most attributes in one fingerprint. Default 64.
	MaxAttrs int
	// MaxAtRules is the most entries in one target's atRules. Default 64.
	MaxAtRules int
}

func (l EditLimits) get(v, def int) int {
	switch {
	case v == 0:
		return def
	case v < 0:
		return int(^uint(0) >> 1)
	}
	return v
}

// EditFile is a decoded edit envelope: the saved edits of one transaction.
type EditFile struct {
	// Document describes what the edits were made against. It is
	// informative; replay does not use it.
	Document *DocumentRef
	// Edits are applied in order, all or none.
	Edits []SavedEdit
}

// DocumentRef records the document an envelope's edits were made against.
type DocumentRef struct {
	// URL is where the document came from, when known.
	URL string
	// SHA256 is the hex SHA-256 of the document's bytes, when it had any.
	SHA256 string
}

// Fingerprint identifies what a target looked like when it was saved. For an
// element target Tag, Attrs, Text and Path are set; for a text or comment
// target only Text; for a rule target only Declarations. Hashes are written
// "sha256:" followed by lower-case hex.
type Fingerprint struct {
	Tag          string
	Attrs        map[string]string
	Text         string
	Path         string
	Declarations string
	// PathText is the text Path hashes: "html[1]/body[2]/div[1]", each step
	// the tag and its 1-based position among element siblings. It is set by
	// [ElementFingerprint] and is not part of the saved form.
	PathText string
	// has records which members the file had, so a file writes back as it was
	// read.
	has uint8
}

const (
	fpTag uint8 = 1 << iota
	fpAttrs
	fpText
	fpPath
	fpDecl
)

// Anchor is the source range of an element's start tag through its end, in
// bytes of the original input, and the hash of those bytes.
type Anchor struct {
	Start, End int
	Bytes      string
}

// Target names what an edit acts on, durably enough to find it again.
//
// An element target has a Locator (a selector that was unique in the document
// it was saved from), usually a Fingerprint, and optionally an Anchor. A text
// or comment target has Kind "text" or "comment", a Parent element target, an
// Index among the parent's child nodes and a Fingerprint with Text. A rule
// target has Kind "rule", a Sheet, the rule's Selector (white space collapsed;
// "@name prelude" for an at-rule), the Selectors of the enclosing rules in
// AtRules, an Index among rules with the same selector and enclosing rules,
// and a Fingerprint with Declarations.
type Target struct {
	Kind        string
	Locator     string
	Fingerprint *Fingerprint
	Anchor      *Anchor
	Parent      *Target
	Index       int
	HasIndex    bool
	Sheet       string
	Selector    string
	AtRules     []string
}

// SavedEdit is one edit of an envelope. Which members matter depends on Op:
// "setAttribute" (Name, Value), "removeAttribute" (Name), "replaceText"
// (Text), "insertBefore", "insertAfter", "prepend", "append", "replace"
// (HTML), "wrap" (HTML, Count), "unwrap", "remove", "setStyle" and
// "setDeclaration" (Property, Value, Important), "removeStyle" and
// "removeDeclaration" (Property), "insertRule" (CSS and one of Before, After,
// End or EndOfSheet with Sheet), "removeRule", and "replaceRule" (CSS).
//
// A member the file did not have is the zero value; Has reports which were
// present, since "name": "" differs from no name.
type SavedEdit struct {
	Op       string
	Target   *Target
	Name     string
	Value    string
	Text     string
	HTML     string
	Count    int
	Property string
	// Important is the "important" flag of setStyle and setDeclaration.
	Important bool
	CSS       string
	// Before, After and End place an insertRule next to a rule target;
	// EndOfSheet is `"end": true`, with the sheet named by Sheet.
	Before, After, End *Target
	EndOfSheet         bool
	Sheet              string
	// Meta is the edit's opaque meta value as compact JSON, or nil.
	Meta json.RawMessage

	has SavedMember
}

// SavedMember names a member of a [SavedEdit] that the edit file may or may
// not have, for [SavedEdit.Has] and [SavedEdit.Set]. Several combine with |.
type SavedMember uint16

// The members of a SavedEdit that can be absent.
const (
	MemberName SavedMember = 1 << iota
	MemberValue
	MemberText
	MemberHTML
	MemberCount
	MemberProperty
	MemberImportant
	MemberCSS
	MemberSheet
)

// Has reports whether the edit has all the members in the bit set m
// (MemberName, MemberValue, …).
func (e *SavedEdit) Has(m SavedMember) bool { return e != nil && e.has&m == m }

// Set marks members as present; use it when building an edit by hand.
func (e *SavedEdit) Set(m SavedMember) { e.has |= m }

// ReadEditFile reads an edit envelope. Unknown members are ignored at every
// level, duplicate members keep the last value, a UTF-8 byte order mark is
// skipped, and text after the top-level value is an error, as are an edit
// that is not an object, a "format" other than "onehtml-edits" and a
// "version" other than the number 1. An edit with no "op" is accepted here;
// replay reports it invalid. limits bound the input before anything is built;
// the zero value selects the defaults.
func ReadEditFile(data []byte, opts ...EditFileOption) (*EditFile, error) {
	var cfg editFileConfig
	for _, f := range opts {
		if f != nil {
			f(&cfg)
		}
	}
	lim := cfg.limits
	maxBytes := lim.get(lim.MaxBytes, 32<<20)
	if len(data) > maxBytes {
		return nil, limitErr("input of %d bytes exceeds the limit of %d", len(data), maxBytes)
	}
	base := 0
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		base = 3
		data = data[3:]
	}
	// JSON text is UTF-8 (RFC 8259 section 8.1); encoding/json would quietly
	// replace the bad bytes, which would change what an edit says.
	if !u8.Valid(data) {
		i := 0
		for i < len(data) {
			r, n := u8.DecodeRune(data[i:])
			if r == u8.RuneError && n == 1 {
				break
			}
			i += n
		}
		return nil, at(syntaxErr("not valid UTF-8"), base+i)
	}
	if err := prescan(data, base, lim.get(lim.MaxDepth, 32), lim.get(lim.MaxString, 16<<20), lim.get(lim.MaxEdits, 100000)); err != nil {
		return nil, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		off := -1
		switch je := err.(type) {
		case *json.SyntaxError:
			off = base + int(je.Offset)
		case *json.UnmarshalTypeError:
			off = base + int(je.Offset)
		}
		return nil, at(syntaxErr("not a JSON object: %v", err), off)
	}
	var format string
	if raw, ok := top["format"]; !ok || json.Unmarshal(raw, &format) != nil || format != "onehtml-edits" {
		return nil, syntaxErr(`"format" must be "onehtml-edits"`)
	}
	if raw, ok := top["version"]; !ok || !isNumberOne(raw) {
		return nil, syntaxErr(`"version" must be the number 1`)
	}
	f := &EditFile{}
	if raw, ok := top["document"]; ok && !isNull(raw) {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil {
			return nil, syntaxErr(`"document" must be an object`)
		}
		f.Document = &DocumentRef{}
		if err := strMember(m, "url", &f.Document.URL); err != nil {
			return nil, err
		}
		if err := strMember(m, "sha256", &f.Document.SHA256); err != nil {
			return nil, err
		}
	}
	var rawEdits []json.RawMessage
	if raw, ok := top["edits"]; ok && !isNull(raw) {
		if err := json.Unmarshal(raw, &rawEdits); err != nil {
			return nil, syntaxErr(`"edits" must be an array of objects`)
		}
	}
	maxMeta := lim.get(lim.MaxMeta, 64<<10)
	totalMeta := 0
	metaBudget := maxMeta
	if maxMeta < int(^uint(0)>>1)/256 {
		metaBudget = maxMeta * 256
	}
	for i, raw := range rawEdits {
		var m map[string]json.RawMessage
		if bytes.TrimSpace(raw)[0] != '{' || json.Unmarshal(raw, &m) != nil {
			return nil, syntaxErr("edit %d is not an object", i)
		}
		e, err := readEdit(m, lim)
		if err != nil {
			return nil, fmt.Errorf("edit %d: %w", i, err)
		}
		if len(e.Meta) > maxMeta {
			return nil, limitErr("edit %d: meta of %d bytes exceeds the limit of %d", i, len(e.Meta), maxMeta)
		}
		if totalMeta += len(e.Meta); totalMeta > metaBudget {
			return nil, limitErr("meta of the envelope exceeds %d bytes", metaBudget)
		}
		f.Edits = append(f.Edits, *e)
	}
	return f, nil
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

func isNumberOne(raw json.RawMessage) bool {
	s := string(bytes.TrimSpace(raw))
	if s == "" || (s[0] != '-' && (s[0] < '0' || s[0] > '9')) {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && f == 1
}

// prescan checks size-like limits on the raw JSON with an explicit depth
// counter, before anything is decoded into memory.
func prescan(b []byte, base, maxDepth, maxString, maxEdits int) error {
	depth := 0
	edits := 0
	var key1 string
	inEdits := false
	for i := 0; i < len(b); i++ {
		switch c := b[i]; c {
		case '{', '[':
			depth++
			if depth > maxDepth {
				return at(limitErr("nesting deeper than %d", maxDepth), base+i)
			}
			if c == '[' && depth == 2 && key1 == "edits" {
				inEdits = true
			}
			if c == '{' && depth == 3 && inEdits {
				if edits++; edits > maxEdits {
					return at(limitErr("more than %d edits", maxEdits), base+i)
				}
			}
		case '}', ']':
			if depth == 2 && c == ']' {
				inEdits = false
			}
			depth--
			if depth < 0 {
				return at(syntaxErr("unbalanced brackets"), base+i)
			}
		case '"':
			j := i + 1
			for j < len(b) && b[j] != '"' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			if j-i-1 > maxString {
				return at(limitErr("a string exceeds %d bytes", maxString), base+i)
			}
			if depth == 1 && j < len(b) {
				k := j + 1
				for k < len(b) && (b[k] == ' ' || b[k] == '\n' || b[k] == '\r' || b[k] == '\t') {
					k++
				}
				if k < len(b) && b[k] == ':' && j-i < 64 {
					key1 = string(b[i+1 : j])
				}
			}
			i = j
		}
	}
	return nil
}

func strMember(m map[string]json.RawMessage, key string, dst *string) error {
	raw, ok := m[key]
	if !ok || isNull(raw) {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return syntaxErr("%q must be a string", key)
	}
	*dst = validString(*dst)
	return nil
}

func validString(s string) string {
	if u8.ValidString(s) {
		return s
	}
	return string([]rune(s))
}

func readEdit(m map[string]json.RawMessage, lim EditLimits) (*SavedEdit, error) {
	e := &SavedEdit{}
	str := func(key string, dst *string, bit SavedMember) error {
		if raw, ok := m[key]; ok && !isNull(raw) {
			if err := strMember(m, key, dst); err != nil {
				return err
			}
			e.has |= bit
		}
		return nil
	}
	var op string
	if err := strMember(m, "op", &op); err != nil {
		return nil, err
	}
	e.Op = op
	for _, f := range []struct {
		k string
		d *string
		b SavedMember
	}{{"name", &e.Name, MemberName}, {"value", &e.Value, MemberValue}, {"text", &e.Text, MemberText}, {"html", &e.HTML, MemberHTML},
		{"property", &e.Property, MemberProperty}, {"css", &e.CSS, MemberCSS}, {"sheet", &e.Sheet, MemberSheet}} {
		if err := str(f.k, f.d, f.b); err != nil {
			return nil, err
		}
	}
	if raw, ok := m["count"]; ok && !isNull(raw) {
		f, err := strconv.ParseFloat(string(bytes.TrimSpace(raw)), 64)
		if err != nil || f != float64(int(f)) || f > 1<<30 || f < -(1<<30) {
			return nil, syntaxErr(`"count" must be an integer`)
		}
		e.Count, e.has = int(f), e.has|MemberCount
	}
	if raw, ok := m["important"]; ok && !isNull(raw) {
		if json.Unmarshal(raw, &e.Important) != nil {
			return nil, syntaxErr(`"important" must be a boolean`)
		}
		e.has |= MemberImportant
	}
	var err error
	if e.Target, err = readTarget(m["target"], lim, 0); err != nil {
		return nil, err
	}
	if e.Before, err = readTarget(m["before"], lim, 0); err != nil {
		return nil, err
	}
	if e.After, err = readTarget(m["after"], lim, 0); err != nil {
		return nil, err
	}
	if raw, ok := m["end"]; ok && !isNull(raw) {
		if bytes.TrimSpace(raw)[0] == '{' {
			if e.End, err = readTarget(raw, lim, 0); err != nil {
				return nil, err
			}
		} else {
			var b bool
			if json.Unmarshal(raw, &b) != nil {
				return nil, syntaxErr(`"end" must be a rule target or true`)
			}
			e.EndOfSheet = b
		}
	}
	if raw, ok := m["meta"]; ok && !isNull(raw) {
		var buf bytes.Buffer
		if err := json.Compact(&buf, raw); err != nil {
			return nil, syntaxErr("meta: %v", err)
		}
		e.Meta = buf.Bytes()
	}
	return e, nil
}

func readTarget(raw json.RawMessage, lim EditLimits, depth int) (*Target, error) {
	if len(raw) == 0 || isNull(raw) {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if bytes.TrimSpace(raw)[0] != '{' || json.Unmarshal(raw, &m) != nil {
		return nil, syntaxErr("a target must be an object")
	}
	t := &Target{}
	for _, f := range []struct {
		k string
		d *string
	}{{"kind", &t.Kind}, {"locator", &t.Locator}, {"sheet", &t.Sheet}, {"selector", &t.Selector}} {
		if err := strMember(m, f.k, f.d); err != nil {
			return nil, err
		}
	}
	if r, ok := m["index"]; ok && !isNull(r) {
		f, err := strconv.ParseFloat(string(bytes.TrimSpace(r)), 64)
		if err != nil || f != float64(int(f)) || f < 0 || f > 1<<31 {
			return nil, syntaxErr(`"index" must be a non-negative integer`)
		}
		t.Index, t.HasIndex = int(f), true
	}
	if r, ok := m["atRules"]; ok && !isNull(r) {
		if json.Unmarshal(r, &t.AtRules) != nil {
			return nil, syntaxErr(`"atRules" must be an array of strings`)
		}
		if n := lim.get(lim.MaxAtRules, 64); len(t.AtRules) > n {
			return nil, limitErr("more than %d atRules in a target", n)
		}
	}
	if r, ok := m["fingerprint"]; ok && !isNull(r) {
		var fm map[string]json.RawMessage
		if bytes.TrimSpace(r)[0] != '{' || json.Unmarshal(r, &fm) != nil {
			return nil, syntaxErr(`"fingerprint" must be an object`)
		}
		fp := &Fingerprint{}
		for _, f := range []struct {
			k string
			d *string
			b uint8
		}{{"tag", &fp.Tag, fpTag}, {"text", &fp.Text, fpText}, {"path", &fp.Path, fpPath}, {"declarations", &fp.Declarations, fpDecl}} {
			if raw, ok := fm[f.k]; ok && !isNull(raw) {
				if err := strMember(fm, f.k, f.d); err != nil {
					return nil, err
				}
				fp.has |= f.b
			}
		}
		if r, ok := fm["attrs"]; ok && !isNull(r) {
			if json.Unmarshal(r, &fp.Attrs) != nil {
				return nil, syntaxErr(`fingerprint "attrs" must be an object of strings`)
			}
			if n := lim.get(lim.MaxAttrs, 64); len(fp.Attrs) > n {
				return nil, limitErr("more than %d attributes in a fingerprint", n)
			}
			fp.has |= fpAttrs
		}
		t.Fingerprint = fp
	}
	if r, ok := m["anchor"]; ok && !isNull(r) {
		var am struct {
			Start, End *float64
			Bytes      *string
		}
		if json.Unmarshal(r, &am) != nil || am.Start == nil || am.End == nil || am.Bytes == nil {
			return nil, syntaxErr(`"anchor" needs start, end and bytes`)
		}
		t.Anchor = &Anchor{Start: int(*am.Start), End: int(*am.End), Bytes: *am.Bytes}
	}
	if depth < 4 {
		var err error
		if t.Parent, err = readTarget(m["parent"], lim, depth+1); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// MarshalEditFile writes the envelope as compact JSON in the format's fixed
// member order. The same envelope always gives the same bytes: strings are
// escaped only as RFC 8259 requires plus the C0 controls; non-ASCII text,
// "<", ">", "&" and "'" are written as they are.
//
// With [WithEditFileIndent] the same JSON value is written indented by two
// spaces per level, one member or array item per line; the format defines no
// layout, so only the value is the same.
func MarshalEditFile(f *EditFile, opts ...MarshalOption) []byte {
	var cfg marshalConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	out := marshalEditFile(f)
	if cfg.indent {
		var b bytes.Buffer
		if json.Indent(&b, out, "", "  ") == nil {
			return b.Bytes()
		}
	}
	return out
}

// MarshalOption configures [MarshalEditFile].
type MarshalOption func(*marshalConfig)

type marshalConfig struct{ indent bool }

// WithEditFileIndent writes the envelope indented, for people to read.
func WithEditFileIndent(on bool) MarshalOption { return func(c *marshalConfig) { c.indent = on } }

func marshalEditFile(f *EditFile) []byte {
	if f == nil {
		f = &EditFile{}
	}
	var w jsonWriter
	w.raw(`{"format":"onehtml-edits","version":1`)
	if f.Document != nil {
		w.raw(`,"document":{`)
		first := true
		if f.Document.URL != "" {
			w.raw(`"url":`)
			w.str(f.Document.URL)
			first = false
		}
		if f.Document.SHA256 != "" {
			if !first {
				w.raw(",")
			}
			w.raw(`"sha256":`)
			w.str(f.Document.SHA256)
		}
		w.raw("}")
	}
	w.raw(`,"edits":[`)
	for i := range f.Edits {
		if i > 0 {
			w.raw(",")
		}
		w.edit(&f.Edits[i])
	}
	w.raw("]}")
	return w.b
}

type jsonWriter struct{ b []byte }

func (w *jsonWriter) raw(s string) { w.b = append(w.b, s...) }

func (w *jsonWriter) str(s string) {
	w.b = append(w.b, '"')
	for _, r := range validString(s) {
		switch {
		case r == '"':
			w.raw(`\"`)
		case r == '\\':
			w.raw(`\\`)
		case r == '\n':
			w.raw(`\n`)
		case r == '\r':
			w.raw(`\r`)
		case r == '\t':
			w.raw(`\t`)
		case r == '\b':
			w.raw(`\b`)
		case r == '\f':
			w.raw(`\f`)
		case r < 0x20:
			w.raw(fmt.Sprintf(`\u%04x`, r))
		default:
			w.b = u8.AppendRune(w.b, r)
		}
	}
	w.b = append(w.b, '"')
}

func (w *jsonWriter) member(name string, first *bool) {
	if !*first {
		w.raw(",")
	}
	*first = false
	w.str(name)
	w.raw(":")
}

func (w *jsonWriter) edit(e *SavedEdit) {
	w.raw("{")
	first := true
	if e.Op != "" {
		w.member("op", &first)
		w.str(e.Op)
	}
	if e.Target != nil {
		w.member("target", &first)
		w.target(e.Target)
	}
	for _, f := range []struct {
		k string
		v string
		b SavedMember
	}{{"name", e.Name, MemberName}, {"value", e.Value, MemberValue}, {"text", e.Text, MemberText}, {"html", e.HTML, MemberHTML}} {
		if e.has&f.b != 0 {
			w.member(f.k, &first)
			w.str(f.v)
		}
	}
	if e.has&MemberCount != 0 {
		w.member("count", &first)
		w.raw(strconv.Itoa(e.Count))
	}
	if e.has&MemberProperty != 0 {
		w.member("property", &first)
		w.str(e.Property)
	}
	if e.has&MemberImportant != 0 {
		w.member("important", &first)
		w.raw(strconv.FormatBool(e.Important))
	}
	if e.has&MemberCSS != 0 {
		w.member("css", &first)
		w.str(e.CSS)
	}
	for _, p := range []struct {
		k string
		t *Target
	}{{"before", e.Before}, {"after", e.After}, {"end", e.End}} {
		if p.t != nil {
			w.member(p.k, &first)
			w.target(p.t)
		}
	}
	if e.EndOfSheet {
		w.member("end", &first)
		w.raw("true")
	}
	if e.has&MemberSheet != 0 {
		w.member("sheet", &first)
		w.str(e.Sheet)
	}
	if len(e.Meta) > 0 {
		w.member("meta", &first)
		w.raw(string(e.Meta))
	}
	w.raw("}")
}

func (w *jsonWriter) target(t *Target) {
	w.raw("{")
	first := true
	if t.Kind != "" {
		w.member("kind", &first)
		w.str(t.Kind)
	}
	if t.Locator != "" {
		w.member("locator", &first)
		w.str(t.Locator)
	}
	if fp := t.Fingerprint; fp != nil {
		w.member("fingerprint", &first)
		w.raw("{")
		f2 := true
		if fp.has&fpTag != 0 {
			w.member("tag", &f2)
			w.str(fp.Tag)
		}
		if fp.has&fpAttrs != 0 {
			w.member("attrs", &f2)
			w.raw("{")
			keys := make([]string, 0, len(fp.Attrs))
			for k := range fp.Attrs {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			f3 := true
			for _, k := range keys {
				w.member(k, &f3)
				w.str(fp.Attrs[k])
			}
			w.raw("}")
		}
		if fp.has&fpText != 0 {
			w.member("text", &f2)
			w.str(fp.Text)
		}
		if fp.has&fpPath != 0 {
			w.member("path", &f2)
			w.str(fp.Path)
		}
		if fp.has&fpDecl != 0 {
			w.member("declarations", &f2)
			w.str(fp.Declarations)
		}
		w.raw("}")
	}
	if a := t.Anchor; a != nil {
		w.member("anchor", &first)
		w.raw(fmt.Sprintf(`{"start":%d,"end":%d,"bytes":`, a.Start, a.End))
		w.str(a.Bytes)
		w.raw("}")
	}
	if t.Parent != nil {
		w.member("parent", &first)
		w.target(t.Parent)
	}
	if t.HasIndex {
		w.member("index", &first)
		w.raw(strconv.Itoa(t.Index))
	}
	if t.Sheet != "" {
		w.member("sheet", &first)
		w.str(t.Sheet)
	}
	if t.Selector != "" {
		w.member("selector", &first)
		w.str(t.Selector)
	}
	if t.AtRules != nil {
		w.member("atRules", &first)
		w.raw("[")
		for i, s := range t.AtRules {
			if i > 0 {
				w.raw(",")
			}
			w.str(s)
		}
		w.raw("]")
	}
	w.raw("}")
}
