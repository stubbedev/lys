// Package digest reads from the Markdown of a note what it is listed and found
// by.
package digest

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/lib/frontmatter"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// Pin is text with the setting that a pinned note has, or without it.
func Pin(text []byte, to bool) []byte {
	value := ""
	if to {
		value = "true"
	}
	return []byte(frontmatter.Set(string(text), "pinned", value))
}

const (
	maxTitle   = 200
	maxExcerpt = 1000
)

// Digest is what a note is listed and found by. All of it is UTF-8, whatever
// the note is.
type Digest struct {
	Title string
	// Excerpt is the beginning of what follows the title, line by line.
	Excerpt string
	// Picture is the first picture's address as the note has it.
	Picture string
	// Tags are in small letters and sorted.
	Tags   []string
	Pinned bool
	// Words are the text the note is searched by.
	Words string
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

// Of reads a note. Front matter that is no YAML, or says something else than a
// note does, says nothing: it is for whoever wrote it.
func Of(note []byte) Digest {
	text := strings.ToValidUTF8(string(note), string(unicode.ReplacementChar))
	var says settings
	if err := frontmatter.Read(text, &says); err != nil {
		says = settings{}
	}
	_, text, _ = frontmatter.Cut(text)
	c := collect(richtext.ReadMarkdown(text))
	d := Digest{Title: cut(line(says.Title), maxTitle), Excerpt: lines(c.shown.String()), Picture: c.firstPicture(), Pinned: says.Pinned}
	if d.Title == "" {
		title := firstLine(text)
		d.Title, d.Excerpt = cut(title, maxTitle), strings.TrimSpace(strings.TrimPrefix(d.Excerpt, title))
	}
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
	// all is the text of every block, shown without what is no text to read:
	// HTML and the like.
	all, shown strings.Builder
	tags       []string
	pictures   []string
}

// tag is a word after a "#": letters, digits, "_", "-" and "/", with one that
// is no digit among them.
var tag = regexp.MustCompile(`(?:^|[\s(])#([\p{L}\p{N}_/-]*[\p{L}_][\p{L}\p{N}_/-]*)`)

// apart stands for what is no plain text among the text tags are looked for
// in: code, links and pictures.
const apart = "\ufffc"

func collect(d richtext.Doc) collected {
	var c collected
	for i := range d.Len() {
		b := d.Block(i)
		var plain strings.Builder
		for _, sp := range b.Spans {
			among, isPicture := sp.Style.Link.Picture()
			switch {
			case sp.Rule:
				continue
			case !sp.Picture.IsZero():
				c.sees(sp.Picture.URL())
				c.write(b.Kind, sp.Picture.Name())
				plain.WriteString(apart)
				continue
			case isPicture:
				c.sees(among)
				plain.WriteString(apart)
				if sp.Text == among {
					continue
				}
			case sp.Style.Marks.Has(richtext.Monospace) || !sp.Style.Link.IsZero():
				plain.WriteString(apart)
			default:
				plain.WriteString(sp.Text)
			}
			c.write(b.Kind, sp.Text)
		}
		c.write(b.Kind, "\n")
		if b.Kind == richtext.Code || b.Kind == richtext.Source {
			continue
		}
		for _, found := range tag.FindAllStringSubmatch(plain.String(), -1) {
			c.tags = append(c.tags, strings.TrimRight(found[1], "/-"))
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

func (c *collected) write(k richtext.Kind, text string) {
	c.all.WriteString(text)
	if k != richtext.Source {
		c.shown.WriteString(text)
	}
}
