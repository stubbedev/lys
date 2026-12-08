package html

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/stubbedev/lys/lib/plist"
)

// webArchiveDir is where a web archive's subresources are served.
const webArchiveDir = "webarchive/"

// isWebArchive reports the head of a binary property list, which a web
// archive is.
func isWebArchive(b []byte) bool { return bytes.HasPrefix(b, []byte("bplist00")) }

// webResource is a resource of a web archive: its address, its media
// type, its text encoding, and its bytes.
type webResource struct {
	url, mime, encoding string
	data                []byte
}

// resourceOf reads a web archive's resource dictionary; false for one of
// no data.
func resourceOf(v any) (webResource, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return webResource{}, false
	}
	data, ok := m["WebResourceData"].([]byte)
	if !ok {
		return webResource{}, false
	}
	str := func(key string) string { s, _ := m[key].(string); return s }
	return webResource{url: str("WebResourceURL"), mime: str("WebResourceMIMEType"), encoding: str("WebResourceTextEncodingName"), data: data}, true
}

// openWebArchive reads a Safari web archive: a binary property list of
// its page's main resource and the subresources the page used, its
// pictures and stylesheets. The page is laid out from the archive alone,
// each address of a subresource it names, in its markup and its
// stylesheets, made the path the archive serves it at; nothing is
// fetched, and its links keep their addresses.
func openWebArchive(r io.ReaderAt, size int64) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	v, err := plist.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: a property list that is no web archive", ErrUnsupported)
	}
	main, ok := resourceOf(root["WebMainResource"])
	if !ok {
		return nil, fmt.Errorf("%w: a property list of no web archive's main resource", ErrUnsupported)
	}
	parts := map[string]webResource{}
	paths := map[string]string{}
	subs, _ := root["WebSubresources"].([]any)
	for _, s := range subs {
		res, ok := resourceOf(s)
		if !ok || res.url == "" {
			continue
		}
		if _, dup := paths[res.url]; dup {
			continue
		}
		p := webArchiveDir + strconv.Itoa(len(parts)+1) + extensionOf(res.mime)
		paths[res.url], parts[p] = p, res
	}
	base, _ := url.Parse(main.url)
	page := rewriteMarkup(decodeText(main.data, main.encoding), base, paths)
	for p, res := range parts {
		if strings.HasPrefix(res.mime, "text/css") {
			sheetBase, _ := url.Parse(res.url)
			res.data = []byte(rewriteCSS(decodeText(res.data, res.encoding), sheetBase, paths, webArchiveDir))
			parts[p] = res
		}
	}
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindWebArchive, spine: []Item{item}, manifest: []Item{item}}
	for _, p := range slices.Sorted(maps.Keys(parts)) {
		d.manifest = append(d.manifest, Item{Path: p, Type: parts[p].mime})
	}
	d.meta.Title = markupTitle(page)
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		if res, ok := parts[p]; ok {
			return res.data, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// extensionOf is the extension a part of a media type is served with.
func extensionOf(mime string) string {
	switch strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/svg+xml":
		return ".svg"
	case "image/webp":
		return ".webp"
	case "text/css":
		return ".css"
	}
	return ""
}

// decodeText is text in its encoding as UTF-8, as it is for UTF-8 or an
// encoding it does not know.
func decodeText(b []byte, encoding string) []byte {
	if encoding == "" || strings.EqualFold(encoding, "utf-8") {
		return b
	}
	enc, err := htmlindex.Get(encoding)
	if err != nil {
		return b
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return b
	}
	return out
}

// webAttrs are the attributes that name a resource a page draws with.
var webAttrs = map[string]bool{"src": true, "background": true, "poster": true}

// rewriteMarkup is a page's markup with each address of a subresource
// it names, in a picture's or a stylesheet link's attribute, a style
// attribute or a style element, made the path the archive serves it at,
// as resolved against base.
func rewriteMarkup(page []byte, base *url.URL, paths map[string]string) []byte {
	var out bytes.Buffer
	z := xhtml.NewTokenizer(bytes.NewReader(page))
	inStyle := false
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		raw := z.Raw()
		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			inStyle = tok.Data == "style" && tt == xhtml.StartTagToken
			changed := false
			sheet := tok.Data == "link" && slices.ContainsFunc(tok.Attr, func(a xhtml.Attribute) bool {
				return a.Key == "rel" && strings.Contains(strings.ToLower(a.Val), "stylesheet")
			})
			for i, a := range tok.Attr {
				switch {
				case webAttrs[a.Key] || a.Key == "href" && sheet:
					if p, ok := paths[resolveURL(base, a.Val)]; ok {
						tok.Attr[i].Val, changed = p, true
					}
				case a.Key == "style":
					if css := rewriteCSS([]byte(a.Val), base, paths, ""); css != a.Val {
						tok.Attr[i].Val, changed = css, true
					}
				}
			}
			if changed {
				out.WriteString(tok.String())
				continue
			}
		case xhtml.EndTagToken:
			inStyle = false
		case xhtml.TextToken:
			if inStyle {
				out.WriteString(rewriteCSS(raw, base, paths, ""))
				continue
			}
		}
		out.Write(raw)
	}
	return out.Bytes()
}

// webCSSURL is a url() of a stylesheet.
var webCSSURL = regexp.MustCompile(`url\(\s*(['"]?)([^'")]*)(['"]?)\s*\)`)

// rewriteCSS is a stylesheet with each url() of a subresource made the
// path the archive serves it at, as resolved against base, relative to
// the directory dir the stylesheet itself is served from.
func rewriteCSS(css []byte, base *url.URL, paths map[string]string, dir string) string {
	return string(webCSSURL.ReplaceAllFunc(css, func(m []byte) []byte {
		sub := webCSSURL.FindSubmatch(m)
		if p, ok := paths[resolveURL(base, string(sub[2]))]; ok {
			return []byte("url(" + strings.TrimPrefix(p, dir) + ")")
		}
		return m
	}))
}

// resolveURL is ref resolved against base, as the archive keeps
// addresses; ref itself where it does not parse.
func resolveURL(base *url.URL, ref string) string {
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ref
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return u.String()
}
