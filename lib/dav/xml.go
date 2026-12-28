package dav

import (
	"encoding/xml"
	"fmt"
	"io"
	"iter"
	"net/url"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/fileuri"
)

// Element is an XML element: what requests and answers are made of.
type Element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []Element  `xml:",any"`
}

// Node is an element that holds children.
func Node(name xml.Name, children ...Element) Element {
	return Element{XMLName: name, Children: children}
}

// Leaf is an element that holds text.
func Leaf(name xml.Name, text string) Element {
	return Element{XMLName: name, Text: text}
}

// Named is an empty element of each of names.
func Named(names ...xml.Name) []Element {
	out := make([]Element, len(names))
	for i, name := range names {
		out[i].XMLName = name
	}
	return out
}

// Child is the first child called name.
func (e Element) Child(name xml.Name) (Element, bool) {
	for c := range e.All(name) {
		return c, true
	}
	return Element{}, false
}

// Has reports a child called name.
func (e Element) Has(name xml.Name) bool {
	_, ok := e.Child(name)
	return ok
}

// All is the children called name, in order.
func (e Element) All(name xml.Name) iter.Seq[Element] {
	return func(yield func(Element) bool) {
		for _, c := range e.Children {
			if c.XMLName == name && !yield(c) {
				return
			}
		}
	}
}

// Trimmed is the text of e without the white space around it.
func (e Element) Trimmed() string { return strings.TrimSpace(e.Text) }

// Attr is the value of the attribute of e called name, "" for none.
func (e Element) Attr(name string) string {
	for _, a := range e.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// Encode is e as an XML document.
func (e Element) Encode() ([]byte, error) {
	body, err := xml.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("write <%s>: %w", e.XMLName.Local, err)
	}
	return append([]byte(xml.Header), body...), nil
}

// Decode reads an XML document whose root is called name.
func Decode(r io.Reader, name xml.Name) (Element, error) {
	var e Element
	if err := xml.NewDecoder(r).Decode(&e); err != nil {
		return Element{}, fmt.Errorf("read <%s>: %w", name.Local, err)
	}
	if e.XMLName != name {
		return Element{}, fmt.Errorf("read <%s>: the answer is <%s> of %q", name.Local, e.XMLName.Local, e.XMLName.Space)
	}
	return e, nil
}

// Multistatus is an answer about several resources (RFC 4918 section
// 13).
type Multistatus struct {
	// URL is where the answer came from, once redirects were followed.
	URL       *url.URL
	Responses []Response
	SyncToken string
}

// Response is what a Multistatus says of one resource.
type Response struct {
	// Href is the resource as the server wrote it.
	Href string
	// Status is the status of the resource as a whole, 0 when the answer
	// has one for each property instead.
	Status int
	// Props are the properties the server found.
	Props []Element
	// Refused are the statuses of the properties it did not answer with.
	Refused []int
	// Condition is the precondition that failed, if the server names one.
	Condition xml.Name

	base *url.URL
}

// URL is the resource's address.
func (r Response) URL() (*url.URL, error) {
	u, err := r.base.Parse(strings.TrimSpace(r.Href))
	if err != nil {
		return nil, fmt.Errorf("the address of a resource: %w", err)
	}
	if u.Path == "" {
		return nil, fmt.Errorf("the address of a resource, %q, has no path", r.Href)
	}
	return canonical(u), nil
}

// Prop is the property called name, if the server found it.
func (r Response) Prop(name xml.Name) (Element, bool) {
	return Element{Children: r.Props}.Child(name)
}

// text is the property called name as text, "" when there is none.
func (r Response) text(name xml.Name) string {
	e, _ := r.Prop(name)
	return e.Trimmed()
}

// hrefs are the addresses the property called name holds.
func (r Response) hrefs(name xml.Name) ([]*url.URL, error) {
	prop, _ := r.Prop(name)
	var out []*url.URL
	for h := range prop.All(ElemHref) {
		u, err := Response{Href: h.Text, base: r.base}.URL()
		if err != nil {
			return nil, fmt.Errorf("<%s>: %w", name.Local, err)
		}
		out = append(out, u)
	}
	return out, nil
}

// href is the first address the property called name holds, nil when
// there is none.
func (r Response) href(name xml.Name) (*url.URL, error) {
	all, err := r.hrefs(name)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	return all[0], nil
}

// ReadMultistatus reads the multistatus that base answered with.
func ReadMultistatus(r io.Reader, base *url.URL) (Multistatus, error) {
	root, err := Decode(r, ElemMultistatus)
	if err != nil {
		return Multistatus{}, err
	}
	ms := Multistatus{URL: base, Responses: make([]Response, 0, len(root.Children))}
	for _, e := range root.Children {
		switch e.XMLName {
		case PropSyncToken:
			ms.SyncToken = e.Trimmed()
		case ElemResponse:
			ms.Responses, err = appendResponses(ms.Responses, e, base)
			if err != nil {
				return Multistatus{}, err
			}
		}
	}
	return ms, nil
}

// appendResponses adds what the <response> e says, of each resource it
// names, to out.
func appendResponses(out []Response, e Element, base *url.URL) ([]Response, error) {
	shared := Response{base: base}
	if s, ok := e.Child(ElemStatus); ok {
		code, err := statusCode(s.Text)
		if err != nil {
			return nil, err
		}
		shared.Status = code
	}
	for ps := range e.All(ElemPropstat) {
		status, _ := ps.Child(ElemStatus)
		code, err := statusCode(status.Text)
		if err != nil {
			return nil, err
		}
		if code/100 != 2 {
			shared.Refused = append(shared.Refused, code)
			continue
		}
		prop, _ := ps.Child(ElemProp)
		shared.Props = append(shared.Props, prop.Children...)
	}
	if failed, ok := e.Child(ElemError); ok {
		shared.Condition = condition(failed)
	}
	for h := range e.All(ElemHref) {
		r := shared
		r.Href = h.Text
		out = append(out, r)
	}
	return out, nil
}

// condition is the precondition an <error> names.
func condition(failed Element) xml.Name {
	if len(failed.Children) == 0 {
		return xml.Name{}
	}
	return failed.Children[0].XMLName
}

// statusCode is the code of an HTTP status line.
func statusCode(line string) (int, error) {
	fields := strings.Fields(line)
	if len(fields) >= 2 && strings.HasPrefix(fields[0], "HTTP/") {
		if code, err := strconv.Atoi(fields[1]); err == nil && code >= 100 && code <= 999 {
			return code, nil
		}
	}
	return 0, fmt.Errorf("the status of a resource is %q, no HTTP status line", line)
}

// StatusLine is code as a Multistatus has it.
func StatusLine(code int, text string) string {
	return "HTTP/1.1 " + strconv.Itoa(code) + " " + text
}

// At is the address of the resource at path, not escaped, on the server
// of base.
func At(base *url.URL, path string) *url.URL {
	return &url.URL{Scheme: base.Scheme, Host: base.Host, Path: path, RawPath: fileuri.EncodePath(path)}
}

// canonical is u with its path escaped one way, so that the same
// resource has the same address however a server wrote it. An escaped
// slash is part of a name and stays escaped.
func canonical(u *url.URL) *url.URL {
	segments := strings.Split(u.EscapedPath(), "/")
	for i, s := range segments {
		segments[i] = strings.ReplaceAll(fileuri.EncodePath(string(fileuri.Decode(s))), "/", "%2F")
	}
	out := *u
	out.User, out.Fragment, out.RawFragment = nil, "", ""
	out.RawPath = strings.Join(segments, "/")
	return &out
}

// Href is where a resource is on its server: the escaped path of its
// address, with the query if it has one.
type Href string

// HrefOf is the Href of the resource at u.
func HrefOf(u *url.URL) Href { return Href(canonical(u).RequestURI()) }

// resolve is the address of the resource at h on the server of base.
func (h Href) resolve(base *url.URL) (*url.URL, error) {
	ref, err := url.Parse(string(h))
	if err != nil {
		return nil, fmt.Errorf("%q on %s: %w", string(h), base.Host, err)
	}
	if ref.IsAbs() || ref.Host != "" || !strings.HasPrefix(ref.Path, "/") {
		return nil, fmt.Errorf("%q on %s is no path on a server", string(h), base.Host)
	}
	return base.ResolveReference(ref), nil
}
