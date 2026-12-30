// Package digest reads from the Markdown of a note what it is listed and found
// by.
package digest

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/lib/frontmatter"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// The settings of the front matter that the notes set themselves.
const (
	pinnedKey = "pinned"
	iconKey   = "icon"
)

// Pin is text with the setting that a pinned note has, or without it.
func Pin(text []byte, to bool) []byte {
	value := ""
	if to {
		value = "true"
	}
	return []byte(frontmatter.Set(string(text), pinnedKey, value))
}

// SetIcon is text with the setting of a note that has icon, or without it for
// "".
func SetIcon(text []byte, icon string) []byte {
	value := cut(line(icon), maxIcon)
	if value != "" {
		value = strconv.Quote(value)
	}
	return []byte(frontmatter.Set(string(text), iconKey, value))
}

var ownSetting = regexp.MustCompile(`^(` + pinnedKey + `|` + iconKey + `)[ \t]*:`)

// Apart is text in two: the front matter where it holds nothing but what the
// notes set themselves, or nothing, and what there is to write in.
func Apart(text string) (front, body string) {
	settings, body, ok := frontmatter.Cut(text)
	if !ok {
		return "", text
	}
	for l := range strings.Lines(settings) {
		if !ownSetting.MatchString(l) {
			return "", text
		}
	}
	return text[:len(text)-len(body)], body
}

const (
	maxTitle   = 200
	maxExcerpt = 1000
	maxIcon    = 40
)

// Digest is what a note is listed and found by. All of it is UTF-8, whatever
// the note is.
type Digest struct {
	Title string
	// Excerpt is the beginning of the text that follows the title, line by
	// line, up to the next heading. It has no pictures, nor the tags a line
	// ends with.
	Excerpt string
	// Picture is the first picture's address as the note has it.
	Picture string
	// Tags are in small letters and sorted.
	Tags   []string
	Pinned bool
	// Icon is an emoji or the name of a symbolic icon.
	Icon string
	// Words are the text the note is searched by.
	Words string
	// Links are all but those of pictures, each once.
	Links []richtext.Link
}

// Leads is the note that a link in the one at from is to, or in one that is to
// be in its folder; false for a link to something else.
func Leads(l richtext.Link, from notesapi.ID) (notesapi.Link, bool) {
	if name, ok := l.Note(); ok {
		return notesapi.LinkNamed(name), true
	}
	if a, err := link.Parse(l.String()); err == nil {
		return notesapi.LinkTo(notesapi.ID(a.ID)), a.Kind == link.Note
	}
	file, beside := from.Beside(l.String())
	return notesapi.LinkTo(notesapi.ID(file)), beside && notesapi.HasExtension(file)
}

// Pictures are the addresses of the pictures a note shows, as it has them.
func Pictures(note []byte) []string {
	_, text, _ := frontmatter.Cut(strings.ToValidUTF8(string(note), string(unicode.ReplacementChar)))
	return collect(richtext.ReadMarkdown(text)).pictures
}

// settings are what a note says of itself in its front matter.
type settings struct {
	Title  string `yaml:"title"`
	Tags   tags   `yaml:"tags"`
	Pinned bool   `yaml:"pinned"`
	Icon   string `yaml:"icon"`
}

// tags are a list of YAML, or one line of tags parted by commas or spaces.
type tags []string

func (t *tags) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*t = strings.FieldsFunc(node.Value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		return nil
	}
	return node.Decode((*[]string)(t))
}

// Name is what a note is called, "" for nothing, and its icon: all of a digest
// that is read without reading the whole note.
type Name struct {
	Title, Icon string
}

// NameOf reads what a note is called.
func NameOf(note []byte) Name {
	says, text := read(note)
	title, _ := says.title(text)
	return says.name(title)
}

// read is note in two: what it says of itself, and the rest. Front matter that
// is no YAML, or says something else than a note does, says nothing: it is for
// whoever wrote it.
func read(note []byte) (settings, string) {
	text := strings.ToValidUTF8(string(note), string(unicode.ReplacementChar))
	var says settings
	if err := frontmatter.Read(text, &says); err != nil {
		says = settings{}
	}
	_, text, _ = frontmatter.Cut(text)
	return says, text
}

// title is the title of a note that says says, and then text, and begun the
// same where it is what the text begins with.
func (says settings) title(text string) (title, begun string) {
	if title = line(says.Title); title == "" {
		begun = firstLine(text)
		title = begun
	}
	return title, begun
}

func (says settings) name(title string) Name {
	return Name{Title: cut(title, maxTitle), Icon: cut(line(says.Icon), maxIcon)}
}

// Of reads a note.
func Of(note []byte) Digest {
	says, text := read(note)
	title, begun := says.title(text)
	name, c := says.name(title), collect(richtext.ReadMarkdown(text))
	d := Digest{Title: name.Title, Excerpt: excerpt(c.blocks, begun), Picture: c.firstPicture(), Pinned: says.Pinned, Icon: name.Icon, Links: c.links}
	d.Excerpt = cut(d.Excerpt, maxExcerpt)
	d.Words = strings.TrimSpace(says.Title + "\n" + strings.Join(says.Tags, " ") + "\n" + c.all.String())
	for _, tag := range slices.Concat(says.Tags, c.tags) {
		if tag = strings.ToLower(strings.TrimPrefix(tag, "#")); tag != "" {
			d.Tags = append(d.Tags, tag)
		}
	}
	slices.Sort(d.Tags)
	d.Tags = slices.Compact(d.Tags)
	return d
}

// excerpt is the text of blocks up to the first heading after any, without the
// title they begin with.
func excerpt(blocks []block, title string) string {
	var out []string
	for _, b := range blocks {
		if b.kind.Level() > 0 && len(out) > 0 {
			break
		}
		full, body := lines(b.full), lines(b.body)
		if title != "" && full != "" {
			if rest, begins := strings.CutPrefix(full, title); begins {
				body = strings.TrimSpace(rest)
			}
			title = ""
		}
		switch {
		case b.kind.Level() > 0, b.kind == richtext.Source:
			continue
		case b.kind != richtext.Code:
			body = strings.TrimSpace(lastTags.ReplaceAllString(body, "$1"))
		}
		if body != "" {
			out = append(out, body)
		}
	}
	return strings.Join(out, "\n")
}

// Following is the Markdown of a note that comes after its title: without the
// front matter, and without the line that the note is called by, unless that is
// one of a list, a quote, code or a table, which would lack it.
func Following(note string) string {
	var says settings
	if err := frontmatter.Read(note, &says); err != nil {
		says = settings{}
	}
	_, text, _ := frontmatter.Cut(note)
	if line(says.Title) != "" {
		return text
	}
	begun := strings.TrimLeftFunc(text, unicode.IsSpace)
	first, rest, _ := strings.Cut(begun, "\n")
	d := richtext.ReadMarkdown(first)
	if d.Len() != 1 || firstLine(first) == "" {
		return text
	}
	if b := d.Block(0); b.Quotes > 0 || b.Kind != richtext.Paragraph && b.Kind.Level() == 0 {
		return text
	}
	if under, after, _ := strings.Cut(rest, "\n"); underline.MatchString(under) {
		rest = after
	}
	return strings.TrimLeft(rest, "\r\n")
}

// underline is what makes a heading of the line above it.
var underline = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t\r]*$`)

// firstLine is the text of the first line that has any.
func firstLine(text string) string {
	for l := range strings.Lines(text) {
		var c collected
		if strings.TrimSpace(l) != "" {
			c = collect(richtext.ReadMarkdown(strings.TrimSpace(l)))
		}
		if title := line(c.all.String()); title != "" {
			return title
		}
	}
	return ""
}

// line is text on one line, one space between its words.
func line(text string) string { return strings.Join(strings.Fields(text), " ") }

// lines is text without empty lines, each as line has it.
func lines(text string) string {
	var out []string
	for l := range strings.Lines(text) {
		if l = line(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// cut is the beginning of text, as many runes as limit at most.
func cut(text string, limit int) string {
	n := 0
	for at := range text {
		if n++; n > limit {
			return strings.TrimSpace(text[:at])
		}
	}
	return text
}

// collected is what the blocks of a note hold.
type collected struct {
	// all is the text of every block.
	all      strings.Builder
	blocks   []block
	tags     []string
	pictures []string
	links    []richtext.Link
}

// block is the text of one block, body without the names of its pictures.
type block struct {
	kind       richtext.Kind
	full, body string
}

// tag is a word after a "#": letters, digits, "_", "-" and "/", with one that
// is no digit among them.
var tag = regexp.MustCompile(`(?:^|[\s(])` + tagWord)

// Tag is where a tag stands in a text, in runes, with its "#".
type Tag struct{ Start, End int }

// Tags are the tags in text, a paragraph in which apart stands for code, links
// and pictures.
func Tags(text string) []Tag {
	var out []Tag
	for _, at := range tag.FindAllStringSubmatchIndex(text, -1) {
		word := strings.TrimRight(text[at[2]:at[3]], "/-")
		start := utf8.RuneCountInString(text[:at[2]]) - 1
		out = append(out, Tag{Start: start, End: start + 1 + utf8.RuneCountInString(word)})
	}
	return out
}

const tagWord = `#([\p{L}\p{N}_/-]*[\p{L}_][\p{L}\p{N}_/-]*)`

// lastTags are the tags a line is made of, or has after its last sentence.
var lastTags = regexp.MustCompile(`(?:^|([.!?…:)])\s+)(?:` + tagWord + `(?:\s+|$))+$`)

// apart stands for what is no plain text among the text tags are looked for
// in: code, links and pictures.
const apart = string(richtext.ObjectRune)

func collect(d richtext.Doc) collected {
	var c collected
	for i := range d.Len() {
		b := d.Block(i)
		var plain, full, body strings.Builder
		for _, sp := range b.Spans {
			among, isPicture := sp.Style.Link.Picture()
			switch {
			case sp.Thing != richtext.NoThing:
				continue
			case !sp.Picture.IsZero():
				c.sees(sp.Picture.URL())
				full.WriteString(sp.Picture.Name())
				plain.WriteString(apart)
				continue
			case isPicture:
				c.sees(among)
				plain.WriteString(apart)
				if sp.Text == among {
					continue
				}
			case !sp.Style.Link.IsZero():
				if !slices.Contains(c.links, sp.Style.Link) {
					c.links = append(c.links, sp.Style.Link)
				}
				plain.WriteString(apart)
			case sp.Style.Marks.Has(richtext.Monospace):
				plain.WriteString(apart)
			default:
				plain.WriteString(sp.Text)
			}
			full.WriteString(sp.Text)
			if !isPicture {
				body.WriteString(sp.Text)
			}
		}
		c.all.WriteString(full.String() + "\n")
		c.blocks = append(c.blocks, block{kind: b.Kind, full: full.String(), body: body.String()})
		if b.Kind == richtext.Code || b.Kind == richtext.Source {
			continue
		}
		text := []rune(plain.String())
		for _, found := range Tags(plain.String()) {
			c.tags = append(c.tags, string(text[found.Start+1:found.End]))
		}
	}
	return c
}

func (c *collected) sees(picture string) {
	if !slices.Contains(c.pictures, picture) {
		c.pictures = append(c.pictures, picture)
	}
}

func (c *collected) firstPicture() string {
	if len(c.pictures) == 0 {
		return ""
	}
	return c.pictures[0]
}
