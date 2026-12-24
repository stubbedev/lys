package body

import "net/url"

// locations are the pictures of a message by the address their part gives
// (Content-Location, RFC 2557 section 8).
type locations struct {
	base *url.URL
	cids map[string]string
}

// locationsOf are the pictures of w that have a location, relative to that
// of its HTML, or where it has none to the message (section 5).
func locationsOf(w *walker) locations {
	l := locations{base: &url.URL{Scheme: "thismessage", Path: "/"}, cids: map[string]string{}}
	l.rebase(w.base)
	for _, in := range w.pictures {
		if in.location == "" {
			continue
		}
		if at := l.absolute(in.location); l.cids[at] == "" {
			l.cids[at] = in.cid
		}
	}
	return l
}

// rebase has what is relative be so to v.
func (l *locations) rebase(v string) {
	if u, err := url.Parse(v); err == nil {
		l.base = l.base.ResolveReference(u)
	}
}

func (l *locations) absolute(v string) string {
	u, err := url.Parse(v)
	if err != nil {
		return v
	}
	return l.base.ResolveReference(u).String()
}

// cid is the Content-ID of the picture at v, an address of the HTML.
func (l *locations) cid(v string) (string, bool) {
	if len(l.cids) == 0 {
		return "", false
	}
	cid, ok := l.cids[l.absolute(v)]
	return cid, ok
}
