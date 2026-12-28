// Package davtest is a CalDAV and CardDAV server in memory, for the tests
// of what talks to one. It fails when it is told to, forgets its sync
// tokens, changes items under its client, and refuses to be written to.
package davtest

import (
	"bytes"
	"crypto/subtle"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dav"
)

// The one user of a Server.
const (
	Username = "ada"
	Password = "ebb and flow" //nolint:gosec // of a server in memory
	Address  = "mailto:ada@example.org"
)

// Where a Server has what its user owns.
const (
	Principal        = "/principals/ada/"
	CalendarHome     = "/calendars/ada/"
	AddressBookHome  = "/addressbooks/ada/"
	Inbox            = CalendarHome + "inbox/"
	Outbox           = CalendarHome + "outbox/"
	tokenPrefix      = "davtest:"
	maxRequestLength = 16 << 20
)

// Behaviour is what sets servers apart.
type Behaviour struct {
	// Auth lets requests in; nil lets in everyone.
	Auth Auth
	// NoSync is a server without the sync-collection report.
	NoSync bool
	// NoCTag is a server without ctags.
	NoCTag bool
	// Page is how many changes one sync-collection answer holds, 0 for
	// all.
	Page int
	// Rewrite is what the server makes of an item it is sent; it gives no
	// ETag for one. nil keeps items as they are sent.
	Rewrite func([]byte) []byte
}

// Fate is what becomes of a request.
type Fate struct {
	// Status answers in place of the server, 0 lets it answer.
	Status int
	// Header goes with Status.
	Header http.Header
	// Lose drops the connection once the server has done what was asked,
	// so that the client cannot tell whether it did.
	Lose bool
	// Drop drops the connection before the server does anything.
	Drop bool
}

// Server is a server. Its methods may be called while it serves.
type Server struct {
	mu          sync.Mutex
	behaviour   Behaviour
	decide      func(*http.Request) Fate
	collections map[string]*Collection
	revision    int
	epoch       int
	requests    []string
	busy        []byte
	posted      [][]byte

	http *httptest.Server
}

// New makes a server that is reached through ServeHTTP alone.
func New(b Behaviour) *Server {
	return &Server{behaviour: b, collections: map[string]*Collection{}}
}

// Start runs a server on this machine until the test ends.
func Start(t testing.TB, b Behaviour) *Server {
	t.Helper()
	s := New(b)
	s.http = httptest.NewServer(s)
	t.Cleanup(s.http.Close)
	return s
}

// URL is the address of path on a started server.
func (s *Server) URL(path string) *url.URL {
	base, err := url.Parse(s.http.URL)
	if err != nil {
		panic(err)
	}
	return dav.At(base, path)
}

// Client sends requests to a started server.
func (s *Server) Client() *http.Client { return s.http.Client() }

// Behave changes how the server behaves.
func (s *Server) Behave(change func(*Behaviour)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.behaviour)
}

// Decide has decide tell the fate of each request that was let in, nil
// for none. It runs before the server looks at the request, and may
// change items.
func (s *Server) Decide(decide func(*http.Request) Fate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decide = decide
}

// ForgetTokens makes every sync token given so far one the server does
// not know.
func (s *Server) ForgetTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
}

// SetBusy is the calendar that answers when the user is busy.
func (s *Server) SetBusy(calendar []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = calendar
}

// Posted is what was sent to the outbox.
func (s *Server) Posted() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.posted)
}

// Requests are the method and path of the requests let in since the last
// call.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.requests
	s.requests = nil
	return out
}

// Collection is a calendar or an address book of a Server.
type Collection struct {
	s        *Server
	kind     dav.Kind
	path     string
	props    []dav.Element
	readOnly bool
	items    map[string]*item
	revision int
}

// item is one item, or the trace of one that is gone.
type item struct {
	data     []byte
	mime     string
	revision int
	gone     bool
}

func (i *item) etag() string { return `"` + strconv.Itoa(i.revision) + `"` }

// home is the path that holds the collections of kind.
func home(kind dav.Kind) string {
	if kind == dav.Calendars {
		return CalendarHome
	}
	return AddressBookHome
}

// Add makes the collection of kind called name.
func (s *Server) Add(kind dav.Kind, name string) *Collection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.add(kind, home(kind)+name+"/", []dav.Element{dav.Leaf(dav.PropDisplayName, name)})
}

func (s *Server) add(kind dav.Kind, path string, props []dav.Element) *Collection {
	c := &Collection{s: s, kind: kind, path: path, props: props, items: map[string]*item{}}
	s.collections[path] = c
	return c
}

// URL is the address of the collection on a started server.
func (c *Collection) URL() *url.URL { return c.s.URL(c.path) }

// Path is where the collection is on its server.
func (c *Collection) Path() string { return c.path }

// SetReadOnly has the server refuse every change to the collection, or
// take them again.
func (c *Collection) SetReadOnly(readOnly bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.readOnly = readOnly
}

// Put writes an item as another client would, whatever version it is at.
func (c *Collection) Put(name, data string) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.put(name, []byte(data), c.kind.ContentType())
}

func (c *Collection) put(name string, data []byte, mime string) *item {
	c.s.revision++
	c.revision = c.s.revision
	i := &item{data: data, mime: mime, revision: c.revision}
	c.items[name] = i
	return i
}

// Delete removes an item as another client would.
func (c *Collection) Delete(name string) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.remove(name)
}

func (c *Collection) remove(name string) {
	if i, ok := c.items[name]; ok && !i.gone {
		c.put(name, nil, "").gone = true
	}
}

// Items are the items by name.
func (c *Collection) Items() map[string]string {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	out := map[string]string{}
	for name, i := range c.items {
		if !i.gone {
			out[name] = string(i.data)
		}
	}
	return out
}

// Auth lets requests in.
type Auth interface {
	// Admits reports whether r is signed in.
	Admits(r *http.Request) bool
	// Challenge is what a request that is not is answered with.
	Challenge() string
}

// Basic lets in Username with Password.
type Basic struct{}

// Admits implements Auth.
func (Basic) Admits(r *http.Request) bool {
	user, password, ok := r.BasicAuth()
	return ok && user == Username && subtle.ConstantTimeCompare([]byte(password), []byte(Password)) == 1
}

// Challenge implements Auth.
func (Basic) Challenge() string { return `Basic realm="davtest"` }

// Bearer lets in an access token.
type Bearer struct{ Token string }

// Admits implements Auth.
func (b Bearer) Admits(r *http.Request) bool {
	return r.Header.Get("Authorization") == "Bearer "+b.Token
}

// Challenge implements Auth.
func (Bearer) Challenge() string { return `Bearer realm="davtest", error="invalid_token"` }

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestLength))
	if err != nil {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	s.mu.Lock()
	auth, decide := s.behaviour.Auth, s.decide
	s.mu.Unlock()
	if auth != nil && !auth.Admits(r) {
		w.Header().Set("WWW-Authenticate", auth.Challenge())
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	s.mu.Lock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	s.mu.Unlock()
	var fate Fate
	if decide != nil {
		fate = decide(r)
	}
	if fate.Drop {
		panic(http.ErrAbortHandler)
	}
	if fate.Status != 0 {
		maps.Copy(w.Header(), fate.Header)
		w.WriteHeader(fate.Status)
		return
	}
	s.mu.Lock()
	a := s.answer(r, body)
	s.mu.Unlock()
	if fate.Lose {
		panic(http.ErrAbortHandler)
	}
	a.write(w)
}

// answer is what a request is answered with.
type answer struct {
	status int
	header map[string]string
	body   []byte
}

func (a answer) write(w http.ResponseWriter) {
	for name, value := range a.header {
		w.Header().Set(name, value)
	}
	w.WriteHeader(a.status)
	_, _ = w.Write(a.body)
}

func status(code int) answer { return answer{status: code} }

// document answers with e.
func document(code int, e dav.Element) answer {
	body, err := e.Encode()
	if err != nil {
		panic(err)
	}
	return answer{status: code, header: map[string]string{"Content-Type": dav.ContentTypeXML}, body: body}
}

// refusal answers with a precondition that failed.
func refusal(code int, condition xml.Name) answer {
	return document(code, dav.Node(dav.ElemError, dav.Named(condition)...))
}

// split is the collection path is, or is in, and the name of the item.
func (s *Server) split(path string) (*Collection, string) {
	if c, ok := s.collections[strings.TrimSuffix(path, "/")+"/"]; ok {
		return c, ""
	}
	cut := strings.LastIndexByte(path, '/') + 1
	return s.collections[path[:cut]], path[cut:]
}

// answer does what r asks.
func (s *Server) answer(r *http.Request, body []byte) answer {
	path := r.URL.Path
	for _, kind := range []dav.Kind{dav.Calendars, dav.AddressBooks} {
		if path == kind.WellKnown() {
			return answer{status: http.StatusMovedPermanently, header: map[string]string{"Location": "/"}}
		}
	}
	c, name := s.split(path)
	switch r.Method {
	case dav.MethodPropfind:
		return s.propfind(r, body)
	case dav.MethodMkcalendar, dav.MethodMkcol:
		return s.makeCollection(r, body)
	case http.MethodPost:
		return s.post(path, body)
	}
	if c == nil {
		return status(http.StatusNotFound)
	}
	if name == "" {
		return c.collectionAnswer(r, body)
	}
	return c.itemAnswer(r, name, body)
}

// collectionAnswer does what r asks of the collection itself.
func (c *Collection) collectionAnswer(r *http.Request, body []byte) answer {
	switch r.Method {
	case dav.MethodReport:
		return c.report(body)
	case dav.MethodProppatch:
		return c.proppatch(body)
	case http.MethodDelete:
		if c.readOnly {
			return status(http.StatusForbidden)
		}
		delete(c.s.collections, c.path)
		return status(http.StatusNoContent)
	}
	return status(http.StatusMethodNotAllowed)
}

// itemAnswer does what r asks of the item called name.
func (c *Collection) itemAnswer(r *http.Request, name string, body []byte) answer {
	held := c.items[name]
	there := held != nil && !held.gone
	switch r.Method {
	case http.MethodGet:
		if !there {
			return status(http.StatusNotFound)
		}
		return answer{status: http.StatusOK, header: map[string]string{dav.HeaderETag: held.etag(), "Content-Type": held.mime}, body: held.data}
	case http.MethodPut, http.MethodDelete:
	default:
		return status(http.StatusMethodNotAllowed)
	}
	if c.readOnly {
		return status(http.StatusForbidden)
	}
	wanted := r.Header.Get(dav.HeaderIfMatch)
	if r.Method == http.MethodDelete && !there {
		return status(http.StatusNotFound)
	}
	if there && (r.Header.Get(dav.HeaderIfNoneMatch) == "*" || wanted != "" && wanted != held.etag()) || !there && wanted != "" {
		return status(http.StatusPreconditionFailed)
	}
	if r.Method == http.MethodDelete {
		c.remove(name)
		return status(http.StatusNoContent)
	}
	a := status(http.StatusCreated)
	if there {
		a.status = http.StatusNoContent
	}
	if rewrite := c.s.behaviour.Rewrite; rewrite != nil {
		c.put(name, rewrite(body), r.Header.Get("Content-Type"))
		return a
	}
	a.header = map[string]string{dav.HeaderETag: c.put(name, body, r.Header.Get("Content-Type")).etag()}
	return a
}

// post delivers what is sent to the outbox.
func (s *Server) post(path string, body []byte) answer {
	if path != Outbox {
		return status(http.StatusMethodNotAllowed)
	}
	s.posted = append(s.posted, body)
	r := dav.Node(dav.ElemScheduleResponse, dav.Node(dav.ElemRecipient, dav.Leaf(dav.ElemHref, Address)), dav.Leaf(dav.ElemRequestStatus, "2.0;Success"))
	if s.busy != nil {
		r.Children = append(r.Children, dav.Leaf(dav.PropCalendarData, string(s.busy)))
	}
	return document(http.StatusOK, dav.Node(dav.ElemScheduleAnswer, r))
}

// makeCollection makes the collection r names.
func (s *Server) makeCollection(r *http.Request, body []byte) answer {
	path := strings.TrimSuffix(r.URL.Path, "/") + "/"
	if s.collections[path] != nil {
		return status(http.StatusMethodNotAllowed)
	}
	kind, root := dav.Calendars, dav.ElemMkcalendar
	if r.Method == dav.MethodMkcol {
		kind, root = dav.AddressBooks, dav.ElemMkcol
	}
	if !strings.HasPrefix(path, home(kind)) {
		return status(http.StatusForbidden)
	}
	asked, err := dav.Decode(bytes.NewReader(body), root)
	if err != nil {
		return status(http.StatusBadRequest)
	}
	s.add(kind, path, setProps(nil, asked))
	return status(http.StatusCreated)
}

// setProps is props with what asked sets in it.
func setProps(props []dav.Element, asked dav.Element) []dav.Element {
	for set := range asked.All(dav.ElemSet) {
		prop, _ := set.Child(dav.ElemProp)
		for _, p := range prop.Children {
			if p.XMLName == dav.PropResourceType {
				continue
			}
			props = slices.DeleteFunc(slices.Clone(props), func(old dav.Element) bool { return old.XMLName == p.XMLName })
			props = append(props, p)
		}
	}
	return props
}

// proppatch changes the properties of c.
func (c *Collection) proppatch(body []byte) answer {
	asked, err := dav.Decode(bytes.NewReader(body), dav.ElemPropertyUpdate)
	if err != nil {
		return status(http.StatusBadRequest)
	}
	code := http.StatusOK
	if c.readOnly {
		code = http.StatusForbidden
	} else {
		c.props = setProps(c.props, asked)
	}
	var names []xml.Name
	for set := range asked.All(dav.ElemSet) {
		prop, _ := set.Child(dav.ElemProp)
		for _, p := range prop.Children {
			names = append(names, p.XMLName)
		}
	}
	return multistatus(response(c.path, propstat(code, dav.Named(names...))))
}

// The parts of a multistatus.
func multistatus(responses ...dav.Element) answer {
	return document(http.StatusMultiStatus, dav.Node(dav.ElemMultistatus, responses...))
}

func response(path string, says ...dav.Element) dav.Element {
	return dav.Node(dav.ElemResponse, append([]dav.Element{dav.Leaf(dav.ElemHref, dav.At(&url.URL{}, path).EscapedPath())}, says...)...)
}

func statusOf(code int) dav.Element {
	return dav.Leaf(dav.ElemStatus, dav.StatusLine(code, http.StatusText(code)))
}

func propstat(code int, props []dav.Element) dav.Element {
	return dav.Node(dav.ElemPropstat, dav.Node(dav.ElemProp, props...), statusOf(code))
}

// answered is a response with the asked properties, those of held that
// there are and those there are not.
func answered(path string, held, asked []dav.Element) dav.Element {
	var found, missing []dav.Element
	for _, a := range asked {
		if e, ok := (dav.Element{Children: held}).Child(a.XMLName); ok {
			found = append(found, e)
		} else {
			missing = append(missing, dav.Node(a.XMLName))
		}
	}
	var says []dav.Element
	if len(found) > 0 {
		says = append(says, propstat(http.StatusOK, found))
	}
	if len(missing) > 0 {
		says = append(says, propstat(http.StatusNotFound, missing))
	}
	return response(path, says...)
}

// propfind answers with the properties of the resource r names, and with
// a depth of 1 of those it holds.
func (s *Server) propfind(r *http.Request, body []byte) answer {
	asked, err := dav.Decode(bytes.NewReader(body), dav.ElemPropfind)
	if err != nil {
		return status(http.StatusBadRequest)
	}
	prop, _ := asked.Child(dav.ElemProp)
	path, deep := r.URL.Path, r.Header.Get(dav.HeaderDepth) == "1"
	link := func(name xml.Name, to string) dav.Element { return dav.Node(name, dav.Leaf(dav.ElemHref, to)) }
	folder := dav.Node(dav.PropResourceType, dav.Named(dav.ElemCollection)...)
	user := link(dav.PropUserPrincipal, Principal)
	var out []dav.Element
	switch path {
	case "/":
		out = append(out, answered(path, []dav.Element{folder, user}, prop.Children))
	case Principal:
		out = append(out, answered(path, []dav.Element{
			dav.Node(dav.PropResourceType, dav.Named(dav.ElemPrincipal)...), user, link(dav.PropPrincipalURL, Principal),
			link(dav.PropCalendarHome, CalendarHome), link(dav.PropAddressBookHome, AddressBookHome),
			link(dav.PropInbox, Inbox), link(dav.PropOutbox, Outbox), link(dav.PropUserAddresses, Address),
		}, prop.Children))
	case CalendarHome, AddressBookHome:
		out = append(out, answered(path, []dav.Element{folder, user}, prop.Children))
		if deep {
			for _, at := range slices.Sorted(maps.Keys(s.collections)) {
				if strings.HasPrefix(at, path) {
					out = append(out, answered(at, s.collections[at].properties(), prop.Children))
				}
			}
		}
	default:
		c, name := s.split(path)
		if c == nil || name != "" && (c.items[name] == nil || c.items[name].gone) {
			return status(http.StatusNotFound)
		}
		if name != "" {
			return multistatus(answered(path, c.items[name].properties(c.kind), prop.Children))
		}
		out = append(out, answered(c.path, c.properties(), prop.Children))
		if deep {
			for _, name := range slices.Sorted(maps.Keys(c.items)) {
				if i := c.items[name]; !i.gone {
					out = append(out, answered(c.path+name, i.properties(c.kind), prop.Children))
				}
			}
		}
	}
	return multistatus(out...)
}

// properties are the properties of the item.
func (i *item) properties(kind dav.Kind) []dav.Element {
	return []dav.Element{
		dav.Node(dav.PropResourceType), dav.Leaf(dav.PropETag, i.etag()), dav.Leaf(dav.PropContentType, i.mime),
		dav.Leaf(dav.PropLength, strconv.Itoa(len(i.data))), dav.Leaf(kind.Data(), string(i.data)),
	}
}

// properties are the properties of the collection.
func (c *Collection) properties() []dav.Element {
	may := []xml.Name{dav.ElemMayRead, dav.ElemMayWrite}
	if c.readOnly {
		may = may[:1]
	}
	privileges := dav.Node(dav.PropPrivileges)
	for _, name := range may {
		privileges.Children = append(privileges.Children, dav.Node(dav.ElemPrivilege, dav.Named(name)...))
	}
	out := append([]dav.Element{dav.Node(dav.PropResourceType, dav.Named(dav.ElemCollection, c.kind.ResourceType())...), privileges}, c.props...)
	reports := []xml.Name{c.kind.Multiget()}
	if !c.s.behaviour.NoSync {
		reports = append(reports, dav.ElemSyncCollection)
		out = append(out, dav.Leaf(dav.PropSyncToken, c.token(c.revision)))
	}
	set := dav.Node(dav.PropReports)
	for _, name := range reports {
		set.Children = append(set.Children, dav.Node(dav.ElemReportSupported, dav.Node(dav.ElemReport, dav.Named(name)...)))
	}
	out = append(out, set)
	if !c.s.behaviour.NoCTag {
		out = append(out, dav.Leaf(dav.PropCTag, strconv.Itoa(c.revision)))
	}
	return out
}

// token is the sync token of c at revision.
func (c *Collection) token(revision int) string {
	return fmt.Sprintf("%s%d:%d", tokenPrefix, c.s.epoch, revision)
}

// report answers the report body asks for.
func (c *Collection) report(body []byte) answer {
	var asked dav.Element
	if err := xml.Unmarshal(body, &asked); err != nil {
		return status(http.StatusBadRequest)
	}
	switch asked.XMLName {
	case dav.ElemSyncCollection:
		if c.s.behaviour.NoSync {
			return status(http.StatusNotImplemented)
		}
		return c.syncReport(asked)
	case c.kind.Multiget():
		return c.multiget(asked)
	case dav.ElemFreeBusy:
		if c.s.busy == nil {
			return status(http.StatusForbidden)
		}
		return answer{status: http.StatusOK, header: map[string]string{"Content-Type": c.kind.ContentType()}, body: c.s.busy}
	}
	return status(http.StatusForbidden)
}

// syncReport tells what changed since the token asked has.
func (c *Collection) syncReport(asked dav.Element) answer {
	prop, _ := asked.Child(dav.ElemProp)
	sent, _ := asked.Child(dav.PropSyncToken)
	since, first := 0, sent.Trimmed() == ""
	if !first {
		var epoch int
		if _, err := fmt.Sscanf(sent.Trimmed(), tokenPrefix+"%d:%d", &epoch, &since); err != nil || epoch != c.s.epoch {
			return refusal(http.StatusForbidden, dav.ConditionSyncToken)
		}
	}
	var changed []string
	for name, i := range c.items {
		if i.revision > since && (!first || !i.gone) {
			changed = append(changed, name)
		}
	}
	slices.SortFunc(changed, func(a, b string) int { return c.items[a].revision - c.items[b].revision })
	upTo, more := c.revision, false
	if page := c.s.behaviour.Page; page > 0 && len(changed) > page {
		changed, more = changed[:page], true
		upTo = c.items[changed[page-1]].revision
	}
	var out []dav.Element
	for _, name := range changed {
		if i := c.items[name]; i.gone {
			out = append(out, response(c.path+name, statusOf(http.StatusNotFound)))
		} else {
			out = append(out, answered(c.path+name, i.properties(c.kind), prop.Children))
		}
	}
	if more {
		out = append(out, response(c.path, statusOf(http.StatusInsufficientStorage), dav.Node(dav.ElemError, dav.Named(dav.ConditionMatches)...)))
	}
	return multistatus(append(out, dav.Leaf(dav.PropSyncToken, c.token(upTo)))...)
}

// multiget answers with the items asked names.
func (c *Collection) multiget(asked dav.Element) answer {
	prop, _ := asked.Child(dav.ElemProp)
	var out []dav.Element
	for h := range asked.All(dav.ElemHref) {
		u, err := url.Parse(h.Trimmed())
		if err != nil {
			return status(http.StatusBadRequest)
		}
		name, inside := strings.CutPrefix(u.Path, c.path)
		if i := c.items[name]; !inside || i == nil || i.gone {
			out = append(out, response(u.Path, statusOf(http.StatusNotFound)))
		} else {
			out = append(out, answered(u.Path, i.properties(c.kind), prop.Children))
		}
	}
	return multistatus(out...)
}
