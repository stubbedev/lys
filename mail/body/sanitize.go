package body

import (
	"bytes"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlmark"
	"github.com/stubbedev/lys/lib/urischeme"
)

// dropped are the elements that go with all they hold.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Template: true, atom.Iframe: true, atom.Frame: true, atom.Frameset: true,
	atom.Embed: true, atom.Meta: true, atom.Link: true, atom.Base: true, atom.Source: true, atom.Track: true,
	atom.Param: true, atom.Dialog: true, atom.Annotation: true, atom.AnnotationXml: true,
}

// unwrapped are the elements that leave what they hold: a form, and what
// stands in for a script, a film, a sound or an object that is not run.
var unwrapped = map[atom.Atom]bool{
	atom.Form: true, atom.Picture: true, atom.Noscript: true, atom.Object: true, atom.Applet: true,
	atom.Audio: true, atom.Video: true, atom.Math: true,
}

// controls are the elements of a form, which show and cannot be used.
var controls = map[atom.Atom]bool{atom.Input: true, atom.Button: true, atom.Select: true, atom.Textarea: true}

var fetched = map[string]bool{"src": true, "background": true, "poster": true, "lowsrc": true, "dynsrc": true}

// pictureData begins the address of a picture written in the HTML itself.
const pictureData = urischeme.Data + "image/"

// fragment begins the address of a part of the document itself.
const fragment = "#"

// linkSchemes begin the addresses a link may have, bareHost one written
// without its scheme.
var linkSchemes = []string{
	urischeme.HTTP, urischeme.HTTPS, urischeme.Mailto, urischeme.Tel, urischeme.SMS, urischeme.Webcal, fragment,
}

const bareHost = "www."

var (
	cssImport = regexp.MustCompile(`(?i)@import[^;]*;?`)
	cssURL    = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)"'\s]*))\s*\)`)
)

// sanitizer makes HTML safe. remote is the address a picture at a remote one
// is given, and false for one left out, and carried that of the picture the
// message carries under a Content-ID.
type sanitizer struct {
	located locations
	remote  func(u string) (string, bool)
	carried func(cid string) string
	cids    map[string]bool
}

type sanitized struct {
	markup []byte
	remote []string
	cids   map[string]bool
}

func remoteURL(v string) (string, bool) {
	low := strings.ToLower(v)
	switch {
	case strings.HasPrefix(low, urischeme.HTTP), strings.HasPrefix(low, urischeme.HTTPS):
		return v, true
	case strings.HasPrefix(low, "//"):
		return "https:" + v, true
	}
	return "", false
}

func hasPrefixFold(v string, prefixes []string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(v, p) })
}

// link is the address a link to v opens, relative to the document's own, and
// false for one that opens nothing.
func (s *sanitizer) link(v string) (string, bool) {
	v = strings.TrimSpace(v)
	switch {
	case hasPrefixFold(v, linkSchemes):
		return v, true
	case hasPrefixFold(v, []string{bareHost}):
		return urischeme.HTTPS + v, true
	}
	if u, ok := remoteURL(v); ok {
		return u, true
	}
	at := s.located.absolute(v)
	return at, hasPrefixFold(at, []string{urischeme.HTTP, urischeme.HTTPS})
}

func (s *sanitizer) resource(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if hasPrefixFold(v, []string{pictureData}) {
		return v, true
	}
	if cid, ok := s.located.cid(v); ok {
		s.cids[cid] = true
		return s.carried(cid), true
	}
	if u, ok := remoteURL(v); ok {
		return s.remote(u)
	}
	switch {
	case hasPrefixFold(v, []string{urischeme.CID}):
		cid, err := url.PathUnescape(v[len(urischeme.CID):])
		if err != nil {
			return "", false
		}
		s.cids[cid] = true
		return s.carried(cid), true
	default:
		return "", false
	}
}

// remoteList are the addresses of a message's remote pictures.
type remoteList []string

// name names the picture at the address u, which is listed for that.
func (l *remoteList) name(u string) (string, bool) {
	at := slices.Index(*l, u)
	if at < 0 {
		if _, err := RemoteURL(u); err != nil || len(*l) == MaxRemote {
			return "", false
		}
		at = len(*l)
		*l = append(*l, u)
	}
	return RemotePicture(at), true
}

func (s *sanitizer) css(text string) string {
	text = cssImport.ReplaceAllString(text, "")
	return cssURL.ReplaceAllStringFunc(text, func(m string) string {
		sub := cssURL.FindStringSubmatch(m)
		address := sub[1] + sub[2] + sub[3]
		if strings.HasPrefix(address, fragment) {
			return m
		}
		if v, ok := s.resource(address); ok {
			return `url("` + strings.ReplaceAll(v, `"`, `%22`) + `")`
		}
		return "none"
	})
}

func (s *sanitizer) attrs(n *html.Node) {
	if n.DataAtom == atom.Img {
		sourced(n)
	}
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		switch {
		case a.Namespace != "", strings.HasPrefix(key, "on"), key == "srcset", key == "action", strings.HasPrefix(key, "form"), key == "ping", strings.HasPrefix(key, htmlmark.Prefix):
			continue
		case key == "href":
			v, ok := s.link(a.Val)
			if !ok {
				continue
			}
			a.Val = v
		case fetched[key]:
			v, ok := s.resource(a.Val)
			if !ok {
				continue
			}
			a.Val = v
		case key == "style":
			a.Val = s.css(a.Val)
		}
		kept = append(kept, a)
	}
	n.Attr = kept
}

// sourced has img, one with only a set of sources, take the first of them.
func sourced(img *html.Node) {
	at := -1
	for i, a := range img.Attr {
		switch a.Key {
		case "src":
			return
		case "srcset":
			at = i
		}
	}
	if at < 0 {
		return
	}
	if first := strings.Fields(img.Attr[at].Val); len(first) > 0 {
		img.Attr[at] = html.Attribute{Key: "src", Val: strings.TrimSuffix(first[0], ",")}
	}
}

// inert has the control n of a form show and do nothing.
func inert(n *html.Node) {
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "name" || a.Key == "autofocus" || a.Key == "disabled" })
	n.Attr = append(n.Attr, html.Attribute{Key: "disabled"})
}

// namesColorScheme reports a meta element that says which colour schemes the
// message is written for, and cuts it down to that.
func namesColorScheme(meta *html.Node) bool {
	name := func(a html.Attribute) bool {
		return a.Key == "name" && strings.EqualFold(strings.TrimSpace(a.Val), "color-scheme")
	}
	if !slices.ContainsFunc(meta.Attr, name) {
		return false
	}
	meta.Attr = slices.DeleteFunc(meta.Attr, func(a html.Attribute) bool { return !name(a) && a.Key != "content" })
	return true
}

func (s *sanitizer) clean(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == html.CommentNode:
			n.RemoveChild(c)
		case c.Type != html.ElementNode:
		case c.DataAtom == atom.Meta && namesColorScheme(c):
		case c.Namespace == "svg" && c.DataAtom == atom.Svg:
			s.svg(c)
		case dropped[c.DataAtom]:
			n.RemoveChild(c)
		case unwrapped[c.DataAtom], c.Namespace != "":
			s.clean(c)
			for k := c.FirstChild; k != nil; k = c.FirstChild {
				c.RemoveChild(k)
				n.InsertBefore(k, c)
			}
			n.RemoveChild(c)
		case c.DataAtom == atom.Style:
			for k := c.FirstChild; k != nil; k = k.NextSibling {
				if k.Type == html.TextNode {
					k.Data = s.css(k.Data)
				}
			}
			s.attrs(c)
		case controls[c.DataAtom]:
			s.attrs(c)
			s.clean(c)
			inert(c)
		default:
			s.attrs(c)
			s.clean(c)
		}
		c = next
	}
}

// baseOf is the address the first base element of root gives.
func baseOf(root *html.Node) (string, bool) {
	for n := range root.Descendants() {
		if n.DataAtom != atom.Base {
			continue
		}
		for _, a := range n.Attr {
			if a.Key == "href" {
				return strings.TrimSpace(a.Val), true
			}
		}
	}
	return "", false
}

// sanitize makes the page of a message under subject safe to show.
func sanitize(doc []byte, located locations, subject string) (sanitized, error) {
	root, err := parseHTML(doc)
	if err != nil {
		return sanitized{}, err
	}
	var remote remoteList
	s := &sanitizer{located: located, cids: map[string]bool{}, remote: remote.name, carried: ContentURL}
	if base, ok := baseOf(root); ok {
		s.located.rebase(base)
	}
	s.clean(root)
	markQuote(root, subject)
	var out bytes.Buffer
	if err := html.Render(&out, root); err != nil {
		return sanitized{}, err
	}
	return sanitized{markup: out.Bytes(), remote: remote, cids: s.cids}, nil
}
