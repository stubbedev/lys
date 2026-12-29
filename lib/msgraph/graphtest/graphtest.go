// Package graphtest is a Microsoft Graph in memory, as far as msgraph uses
// it, for the tests of what syncs with it. It fails when it is told to,
// forgets its delta links, changes items under its client, and refuses to be
// written to.
package graphtest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/msgraph"
)

// Owner is the address of the one user of a Server.
const Owner = "owner@example.org"

// root is the path that everything is below.
const root = "/v1.0"

// Behaviour is what sets servers apart.
type Behaviour struct {
	// Auth lets requests in; nil lets in everyone.
	Auth davtest.Auth
	// Page is how many values one answer holds, 0 for as many as are asked
	// for.
	Page int
	// HeedsIfMatch is a server that refuses a change of another version
	// than the one named, which Microsoft does not promise.
	HeedsIfMatch bool
	// Clip is the longest text the server keeps, 0 for any.
	Clip int
	// Astray is where the links between the pages, and to what changes,
	// lead, nil for back to the server.
	Astray *url.URL
}

// Props are a resource, or a part of one, as JSON has it.
type Props map[string]any

// Server is a server. Its methods may be called while it serves.
type Server struct {
	davtest.Front

	mu        sync.Mutex
	behaviour Behaviour
	folders   map[string]*Folder
	revision  int
	epoch     int
	told      []string
}

// Start runs a server on this machine until the test ends.
func Start(t testing.TB, b Behaviour) *Server {
	t.Helper()
	s := &Server{behaviour: b, folders: map[string]*Folder{}}
	s.Listen(t, s)
	return s
}

// Root is the address that stands in for that of Microsoft Graph.
func (s *Server) Root() *url.URL { return s.URL(root) }

// ForgetTokens makes every delta link given so far one the server does not
// know.
func (s *Server) ForgetTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
}

// Told are what guests were written to since the last call, in the order they
// were: "invited", "updated" or "called off", the address, and the day of a
// single time of a series.
func (s *Server) Told() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.told
	s.told = nil
	return out
}

// addresses are the guests of an event the user organises.
func addresses(event Props) []string {
	at := func(p any) string {
		email, _ := p.(map[string]any)["emailAddress"].(map[string]any)
		address, _ := email["address"].(string)
		return address
	}
	list, _ := event["attendees"].([]any)
	if organizer := normal(Props{"is": event["organizer"]})["is"]; organizer == nil || at(organizer) != Owner {
		return nil
	}
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = at(a)
	}
	return out
}

// tell writes to the guests of an event of a change of the properties
// changed, or of its end for none: to those that come or go, and to all when
// anything but who they are changed.
func (s *Server) tell(was, is, changed Props, day string) {
	before, after := addresses(was), addresses(is)
	if day != "" {
		day = " on " + day
	}
	say := func(what, whom string) { s.told = append(s.told, what+" "+whom+day) }
	for _, a := range before {
		if !slices.Contains(after, a) {
			say("called off", a)
		}
	}
	all := slices.ContainsFunc(slices.Collect(maps.Keys(changed)), func(name string) bool {
		return name != "attendees" && name != msgraph.FieldProperties
	})
	for _, a := range after {
		switch {
		case !slices.Contains(before, a):
			say("invited", a)
		case all:
			say("updated", a)
		}
	}
}

// Joining is how to join the meeting at link, as Microsoft ends the body of
// an event with it.
func Joining(link string) string {
	line := `<div style="width:100%; height:20px"><span style="white-space:nowrap; color:gray; opacity:.36">` + strings.Repeat("_", 80) + "</span></div>\r\n"
	return line + `<div class="me-email-text"><div><a class="me-email-headline" href="` + html.EscapeString(link) + `">Join Microsoft Teams Meeting</a></div>` +
		"\r\n<div><span>Conference ID: </span><span>291 633 251#</span></div></div>\r\n" + line
}

// attend has an event be no online meeting any more once its body does not
// say how to join it.
func attend(event Props) {
	meeting, _ := event["onlineMeeting"].(map[string]any)
	link, _ := meeting["joinUrl"].(string)
	body, _ := event["body"].(map[string]any)
	if content, _ := body["content"].(string); link != "" && !strings.Contains(content, html.EscapeString(link)) {
		event["isOnlineMeeting"], event["onlineMeeting"] = false, nil
	}
}

// worded is a resource as it is read by who asks for texts without markup,
// and one who does not ask for its properties.
func worded(r *http.Request, p Props) Props {
	if !strings.Contains(r.URL.Query().Get("$expand"), msgraph.FieldProperties) {
		delete(p, msgraph.FieldProperties)
	}
	body, _ := p["body"].(map[string]any)
	if body["contentType"] == "html" && strings.Contains(r.Header.Get("Prefer"), `outlook.body-content-type="text"`) {
		content, _ := body["content"].(string)
		p["body"] = map[string]any{"contentType": "text", "content": words(content)}
	}
	if inside, ok := p["exceptionOccurrences"].([]any); ok {
		for _, x := range inside {
			if x, ok := x.(Props); ok {
				worded(r, x)
			}
		}
	}
	return p
}

// words are the text of markup, each block a line, and where a link leads
// after it.
func words(markup string) string {
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		panic(err)
	}
	var out strings.Builder
	var write func(*html.Node)
	write = func(n *html.Node) {
		if n.DataAtom == atom.Head {
			return
		}
		if n.Type == html.TextNode {
			out.WriteString(strings.Trim(n.Data, "\r\n"))
		}
		for c := range n.ChildNodes() {
			write(c)
		}
		switch n.DataAtom {
		case atom.A:
			out.WriteString("<" + htmlnode.Attribute(n, "href") + ">")
		case atom.Div, atom.Br, atom.P:
			if text := out.String(); text != "" && !strings.HasSuffix(text, "\n") || n.DataAtom == atom.Br {
				out.WriteString("\r\n")
			}
		}
	}
	write(doc)
	return out.String()
}

// Folder is a calendar, a task list or a folder of contacts of a Server.
type Folder struct {
	s        *Server
	events   bool
	about    Props
	readOnly bool
	items    map[string]*item
}

// item is one resource, or the trace of one that is gone.
type item struct {
	id       string
	props    Props
	revision int
	gone     bool
	// instead is what a series is at single times, by their day, nil for
	// a day it is not.
	instead map[string]Props
}

// The collections that a user has their items in.
const (
	calendars = "me/calendars"
	taskLists = "me/todo/lists"
	contacts  = "me/contactFolders"
)

// AddCalendar makes a calendar, the user's own when main is set.
func (s *Server) AddCalendar(id string, main bool) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addCalendar(id, main)
}

func (s *Server) addCalendar(id string, main bool) *Folder {
	return s.add(calendars+"/"+id+"/events", true, Props{
		"id": id, "name": id, "hexColor": "#0a64c8", "canEdit": true, "isDefaultCalendar": main, "owner": Props{"name": "Ada", "address": Owner},
	})
}

// AddTaskList makes a To Do list.
func (s *Server) AddTaskList(id string) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addTaskList(id)
}

func (s *Server) addTaskList(id string) *Folder {
	return s.add(taskLists+"/"+id+"/tasks", false, Props{"id": id, "displayName": id})
}

// AddContactFolder makes a folder of contacts, that of the contacts in no
// other for "".
func (s *Server) AddContactFolder(id string) *Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addContactFolder(id)
}

func (s *Server) addContactFolder(id string) *Folder {
	if id == "" {
		return s.add("me/contacts", false, nil)
	}
	return s.add(contacts+"/"+id+"/contacts", false, Props{"id": id, "displayName": id})
}

func (s *Server) add(path string, events bool, about Props) *Folder {
	f := &Folder{s: s, events: events, about: about, items: map[string]*item{}}
	s.folders[path] = f
	return f
}

// SetReadOnly has the server refuse every change to the folder, or take them
// again.
func (f *Folder) SetReadOnly(readOnly bool) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.readOnly = readOnly
}

// Put gives the item id props as another client would, and makes it if it is
// not there.
func (f *Folder) Put(id string, props Props) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.put(id, props)
}

// PutInstead gives the series id props on one day of it.
func (f *Folder) PutInstead(id, day string, props Props) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	i := f.items[id]
	f.patchOccurrence(i, day, props)
}

// Delete removes an item as another client would.
func (f *Folder) Delete(id string) {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	f.remove(id)
}

// Items are the items by ID, as they are read.
func (f *Folder) Items() map[string]Props {
	f.s.mu.Lock()
	defer f.s.mu.Unlock()
	out := map[string]Props{}
	for id, i := range f.items {
		if !i.gone {
			out[id] = f.shown(i, true)
		}
	}
	return out
}

func (f *Folder) remove(id string) {
	if i, ok := f.items[id]; ok && !i.gone {
		f.s.revision++
		f.items[id] = &item{id: id, revision: f.s.revision, gone: true}
	}
}

// touch is a change of i.
func (f *Folder) touch(i *item) {
	f.s.revision++
	i.revision = f.s.revision
	i.props["lastModifiedDateTime"] = "2026-01-01T00:00:00Z"
}

func (f *Folder) put(id string, props Props) *item {
	i := f.items[id]
	if i == nil || i.gone {
		i = &item{id: id, props: Props{"createdDateTime": "2026-01-01T00:00:00Z"}}
		if f.events {
			maps.Copy(i.props, Props{
				"iCalUId": "uid-" + id, "organizer": Props{"emailAddress": Props{"name": "Ada", "address": Owner}},
				"responseStatus": Props{"response": "organizer"}, "attendees": []any{}, "showAs": "busy",
			})
		}
		f.items[id] = i
	}
	f.write(i.props, props)
	if f.events && props["recurrence"] != nil {
		i.instead = map[string]Props{}
	}
	f.touch(i)
	return i
}

// write is what the server makes of props that are to be in held.
func (f *Folder) write(held, props Props) {
	for name, value := range normal(props) {
		if clip := f.s.behaviour.Clip; clip > 0 {
			value = clipped(value, clip)
		}
		if at, ok := value.(map[string]any); ok && f.events && (name == "start" || name == "end") {
			held["original"+strings.ToUpper(name[:1])+name[1:]+"TimeZone"] = at["timeZone"]
			at["dateTime"], at["timeZone"] = clockIn(at).UTC().Format("2006-01-02T15:04:05.0000000"), "UTC"
		}
		held[name] = value
	}
	if props["body"] != nil {
		attend(held)
	}
}

// normal is props as they are once read from JSON.
func normal(props Props) Props {
	text, err := json.Marshal(props)
	if err != nil {
		panic(err)
	}
	var out Props
	if err := json.Unmarshal(text, &out); err != nil {
		panic(err)
	}
	return out
}

func clipped(value any, longest int) any {
	switch v := value.(type) {
	case string:
		return v[:min(len(v), longest)]
	case map[string]any:
		if content, ok := v["content"].(string); ok {
			v["content"] = content[:min(len(content), longest)] + "\r\n"
		}
	}
	return value
}

// zones are the zones of Windows that the tests are in.
var zones = [...]struct{ name, location string }{
	{"UTC", "UTC"}, {"Romance Standard Time", "Europe/Paris"}, {"W. Europe Standard Time", "Europe/Berlin"}, {"Eastern Standard Time", "America/New_York"},
}

// clockIn is the instant a dateTimeTimeZone tells.
func clockIn(at map[string]any) time.Time {
	name, _ := at["timeZone"].(string)
	i := slices.IndexFunc(zones[:], func(z struct{ name, location string }) bool { return z.name == name })
	if i < 0 {
		panic("graphtest: no zone " + name)
	}
	loc, err := time.LoadLocation(zones[i].location)
	if err != nil {
		panic(err)
	}
	text, _ := at["dateTime"].(string)
	t, err := time.ParseInLocation("2006-01-02T15:04:05", text, loc)
	if err != nil {
		panic(err)
	}
	return t
}

func (i *item) etag() string { return `W/"` + strconv.Itoa(i.revision) + `"` }

// recurrence is how a series repeats, as far as the server knows.
type recurrence struct {
	Pattern struct {
		Type       string
		Interval   int
		DaysOfWeek []string
	}
	Range struct {
		Type, EndDate       string
		NumberOfOccurrences int
	}
}

// series is the recurrence of an item, nil for none.
func (i *item) series() *recurrence {
	text, err := json.Marshal(i.props["recurrence"])
	if err != nil {
		panic(err)
	}
	var out *recurrence
	if err := json.Unmarshal(text, &out); err != nil {
		panic(err)
	}
	return out
}

// clock is a dateTimeTimeZone of an item.
func (i *item) clock(name string) time.Time {
	at, ok := i.props[name].(map[string]any)
	if !ok {
		panic("graphtest: an event without its " + name)
	}
	return clockIn(at)
}

// shown is an item as it is read, with its exceptions where they are asked
// for.
func (f *Folder) shown(i *item, expanded bool) Props {
	out := maps.Clone(i.props)
	out["id"], out["@odata.etag"] = i.id, i.etag()
	if !f.events {
		return out
	}
	out["type"] = "singleInstance"
	if i.series() == nil {
		return out
	}
	out["type"] = "seriesMaster"
	if !expanded {
		return out
	}
	exceptions, cancelled := []any{}, []any{}
	for _, day := range slices.Sorted(maps.Keys(i.instead)) {
		if i.instead[day] == nil {
			cancelled = append(cancelled, occurrenceID(i, day))
		} else {
			exceptions = append(exceptions, f.occurrence(i, day))
		}
	}
	out["exceptionOccurrences"], out["cancelledOccurrences"] = exceptions, cancelled
	return out
}

func occurrenceID(i *item, day string) string { return "OID." + i.id + "." + day }

// starts is when a series begins, by its own clock, and how long it takes.
func (i *item) starts() (time.Time, time.Duration) {
	name, _ := i.props["originalStartTimeZone"].(string)
	at := i.clock("start")
	loc := clockIn(map[string]any{"timeZone": name, "dateTime": "2026-01-01T00:00:00"}).Location()
	return at.In(loc), i.clock("end").Sub(at)
}

// occurrence is a series on one of its days.
func (f *Folder) occurrence(i *item, day string) Props {
	first, long := i.starts()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	h, m, s := first.Clock()
	at := time.Date(d.Year(), d.Month(), d.Day(), h, m, s, 0, first.Location()).UTC()
	out := maps.Clone(i.props)
	clock := func(t time.Time) any {
		return map[string]any{"dateTime": t.Format("2006-01-02T15:04:05.0000000"), "timeZone": "UTC"}
	}
	maps.Copy(out, Props{
		"id": occurrenceID(i, day), "@odata.etag": i.etag(), "type": "occurrence", "seriesMasterId": i.id, "originalStart": at.Format(time.RFC3339),
		"start": clock(at), "end": clock(at.Add(long)), "recurrence": nil,
	})
	if instead := i.instead[day]; instead != nil {
		maps.Copy(out, instead)
		out["type"] = "exception"
	}
	return out
}

// days are the days of a series between two times. It knows series of days
// and of weeks.
func (i *item) days(from, to time.Time) []string {
	first, long := i.starts()
	pattern, limits := i.series().Pattern, i.series().Range
	var out []string
	for n, told := 0, 0; ; n++ {
		at := first.AddDate(0, 0, n)
		day := at.Format(time.DateOnly)
		if !at.Before(to) || limits.Type == "endDate" && day > limits.EndDate || limits.Type == "numbered" && told >= limits.NumberOfOccurrences {
			return out
		}
		switch pattern.Type {
		case "daily":
			if n%pattern.Interval != 0 {
				continue
			}
		case "weekly":
			week := (n + int(first.Weekday())) / 7
			if week%pattern.Interval != 0 || !slices.Contains(pattern.DaysOfWeek, strings.ToLower(at.Weekday().String())) {
				continue
			}
		default:
			panic(fmt.Sprintf("graphtest: a series that is %v", pattern.Type))
		}
		told++
		if instead, ok := i.instead[day]; at.Add(long).After(from) && (!ok || instead != nil) {
			out = append(out, day)
		}
	}
}

func (f *Folder) patchOccurrence(i *item, day string, props Props) {
	if props == nil {
		i.instead[day] = nil
	} else {
		held := maps.Clone(i.instead[day])
		if held == nil {
			held = Props{}
		}
		f.write(held, props)
		i.instead[day] = held
	}
	f.touch(i)
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Serve(w, r, s.behaviour.Auth, func(body []byte) davtest.Answer {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.answer(r, body)
	})
}

func answer(status int, value any) davtest.Answer {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return davtest.Answer{Status: status, Header: map[string]string{"Content-Type": mediatype.JSON}, Body: body}
}

func refusal(status int, code string) davtest.Answer {
	return answer(status, Props{"error": Props{"code": code, "message": code}})
}

var (
	notFound = refusal(http.StatusNotFound, "ErrorItemNotFound")
	denied   = refusal(http.StatusForbidden, "ErrorAccessDenied")
)

// answer does what r asks.
func (s *Server) answer(r *http.Request, body []byte) davtest.Answer {
	path, ok := strings.CutPrefix(r.URL.Path, root+"/")
	if !ok {
		return notFound
	}
	if path == "$batch" {
		return s.batch(body)
	}
	for _, k := range kinds() {
		if path == k.path {
			return s.collections(r, k, body)
		}
		if id, ok := strings.CutPrefix(path, k.path+"/"); ok && !strings.Contains(id, "/") {
			return s.collection(r, k, id, body)
		}
	}
	if path == "me/calendarView/delta" {
		for _, f := range s.folders {
			if f.about["isDefaultCalendar"] == true {
				return f.delta(r)
			}
		}
		return notFound
	}
	for at, f := range s.folders {
		if path == at {
			return f.answer(r, body)
		}
		if below, ok := strings.CutPrefix(path, at+"/"); ok {
			if below == "delta" && !f.events {
				return f.delta(r)
			}
			return f.itemAnswer(r, below, body)
		}
	}
	return notFound
}

// kind is a kind of collection: where they are, the property of one's name,
// and how one is made.
type kind struct {
	path, name string
	add        func(s *Server, id string) *Folder
}

func kinds() []kind {
	return []kind{
		{calendars, "name", func(s *Server, id string) *Folder { return s.addCalendar(id, false) }},
		{taskLists, "displayName", (*Server).addTaskList},
		{contacts, "displayName", (*Server).addContactFolder},
	}
}

// collections lists the folders of a kind, or makes one.
func (s *Server) collections(r *http.Request, k kind, body []byte) davtest.Answer {
	switch r.Method {
	case http.MethodGet:
		return s.about(k.path)
	case http.MethodPost:
		s.revision++
		f := k.add(s, "AQMk-"+strconv.Itoa(s.revision)+"=")
		return f.rename(k, body, http.StatusCreated)
	}
	return refusal(http.StatusMethodNotAllowed, "invalidRequest")
}

// rename gives a folder the name that body says.
func (f *Folder) rename(k kind, body []byte, status int) davtest.Answer {
	var props Props
	if err := json.Unmarshal(body, &props); err != nil || props[k.name] == nil || len(props) != 1 {
		return refusal(http.StatusBadRequest, "invalidRequest")
	}
	f.about[k.name] = props[k.name]
	return answer(status, f.about)
}

// collection reads, renames or deletes the folder id of a kind.
func (s *Server) collection(r *http.Request, k kind, id string, body []byte) davtest.Answer {
	for at, f := range s.folders {
		if f.about["id"] != id || !strings.HasPrefix(at, k.path+"/") {
			continue
		}
		switch r.Method {
		case http.MethodGet:
			return answer(http.StatusOK, f.about)
		case http.MethodPatch:
			return f.rename(k, body, http.StatusOK)
		case http.MethodDelete:
			if f.about["isDefaultCalendar"] == true {
				return refusal(http.StatusBadRequest, "ErrorDeleteDistinguishedFolder")
			}
			delete(s.folders, at)
			return davtest.Answer{Status: http.StatusNoContent}
		}
		return refusal(http.StatusMethodNotAllowed, "invalidRequest")
	}
	return notFound
}

// about lists the folders below path.
func (s *Server) about(path string) davtest.Answer {
	out := []Props{}
	for _, at := range slices.Sorted(maps.Keys(s.folders)) {
		if strings.HasPrefix(at, path+"/") {
			out = append(out, s.folders[at].about)
		}
	}
	return answer(http.StatusOK, Props{"value": out})
}

func (s *Server) batch(body []byte) davtest.Answer {
	var asked struct {
		Requests []struct {
			ID, Method, URL string
			Headers         map[string]string
			Body            json.RawMessage
		}
	}
	if err := json.Unmarshal(body, &asked); err != nil || len(asked.Requests) > 20 {
		return refusal(http.StatusBadRequest, "invalidRequest")
	}
	out := []Props{}
	for _, one := range asked.Requests {
		r := httptest.NewRequest(one.Method, root+one.URL, bytes.NewReader(one.Body))
		for name, value := range one.Headers {
			r.Header.Set(name, value)
		}
		a := s.answer(r, one.Body)
		out = append(out, Props{"id": one.ID, "status": a.Status, "headers": a.Header, "body": json.RawMessage(a.Body)})
	}
	slices.Reverse(out)
	return answer(http.StatusOK, Props{"responses": out})
}

// nameSought is the name that a filter asks for.
var nameSought = regexp.MustCompile(`startswith\(ep/value, '([^']*)'\)`)

func nameOf(p Props) string {
	list, _ := p[msgraph.FieldProperties].([]any)
	if len(list) == 0 {
		return ""
	}
	name, _ := list[0].(map[string]any)["value"].(string)
	return name
}

// answer lists the items, or makes one.
func (f *Folder) answer(r *http.Request, body []byte) davtest.Answer {
	switch r.Method {
	case http.MethodPost:
		var props Props
		if err := json.Unmarshal(body, &props); err != nil {
			return refusal(http.StatusBadRequest, "invalidRequest")
		}
		if f.readOnly {
			return denied
		}
		id := "AAMk-" + strconv.Itoa(f.s.revision+1) + "="
		made := f.shown(f.put(id, props), false)
		f.s.tell(nil, made, props, "")
		return answer(http.StatusCreated, worded(r, made))
	case http.MethodGet:
	default:
		return refusal(http.StatusMethodNotAllowed, "invalidRequest")
	}
	query := r.URL.Query()
	sought := nameSought.FindStringSubmatch(query.Get("$filter"))
	var out []Props
	for _, i := range f.sorted() {
		if i.gone || sought != nil && !strings.HasPrefix(cmp.Or(nameOf(i.props), "\n"), sought[1]) {
			continue
		}
		out = append(out, worded(r, f.shown(i, false)))
	}
	return f.paged(r, out, "")
}

func (f *Folder) sorted() []*item {
	return slices.SortedFunc(maps.Values(f.items), func(a, b *item) int { return cmp.Compare(a.revision, b.revision) })
}

// paged answers with one page of values, the last with the link delta.
func (f *Folder) paged(r *http.Request, values []Props, delta string) davtest.Answer {
	query := r.URL.Query()
	skip, _ := strconv.Atoi(query.Get("$skip"))
	values = values[min(skip, len(values)):]
	out := Props{"value": append([]Props{}, values...)}
	size := f.s.behaviour.Page
	if size == 0 {
		size, _ = strconv.Atoi(query.Get("$top"))
	}
	if size > 0 && len(values) > size {
		query.Set("$skip", strconv.Itoa(skip+size))
		out["value"], out["@odata.nextLink"] = values[:size], f.s.link(r.URL.Path, query)
	} else if delta != "" {
		out["@odata.deltaLink"] = delta
	}
	return answer(http.StatusOK, out)
}

func (s *Server) link(path string, query url.Values) string {
	u := s.URL(path)
	if astray := s.behaviour.Astray; astray != nil {
		u.Host = astray.Host
	}
	u.RawQuery = query.Encode()
	return u.String()
}

// deltaToken is the parameter of a delta link.
const deltaToken = "$deltatoken"

// delta tells what changed since the link that r follows, or everything.
func (f *Folder) delta(r *http.Request) davtest.Answer {
	query := r.URL.Query()
	since, first := 0, true
	if token := query.Get(deltaToken); token != "" {
		var epoch int
		if _, err := fmt.Sscanf(token, "%d-%d", &epoch, &since); err != nil || epoch != f.s.epoch {
			return refusal(http.StatusGone, "syncStateNotFound")
		}
		first = false
	}
	values := []Props{}
	for _, i := range f.sorted() {
		if i.revision <= since || first && i.gone {
			continue
		}
		values = append(values, f.told(i, r, first)...)
	}
	query.Set(deltaToken, fmt.Sprintf("%d-%d", f.s.epoch, f.s.revision))
	link := f.s.link(r.URL.Path, query)
	if skipped := r.URL.Query().Get("$skip"); skipped != "" {
		query.Del("$skip")
		link = f.s.link(r.URL.Path, query)
	}
	return f.paged(r, values, link)
}

// told is what a delta says of an item: all of it at first, later what may
// have changed alone. That of a calendar has the times of a series in it.
func (f *Folder) told(i *item, r *http.Request, first bool) []Props {
	if i.gone {
		return []Props{{"id": i.id, "@removed": Props{"reason": "deleted"}}}
	}
	short := func(p Props) Props {
		if first {
			return worded(r, p)
		}
		out := Props{"id": p["id"], "@odata.etag": p["@odata.etag"]}
		if of, ok := p["seriesMasterId"]; ok {
			out["seriesMasterId"] = of
		}
		return out
	}
	if !f.events {
		return []Props{short(f.shown(i, false))}
	}
	from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("startDateTime"))
	to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("endDateTime"))
	if err1 != nil || err2 != nil {
		panic("graphtest: a calendar view without its days")
	}
	if i.series() == nil {
		if at, long := i.starts(); !at.Before(to) || !at.Add(long).After(from) {
			return nil
		}
		return []Props{short(f.shown(i, false))}
	}
	var out []Props
	for _, day := range i.days(from, to) {
		out = append(out, short(f.occurrence(i, day)))
	}
	return out
}

// itemAnswer does what r asks of the item at path, or of a time of a
// series.
func (f *Folder) itemAnswer(r *http.Request, path string, body []byte) davtest.Answer {
	id, action, _ := strings.Cut(path, "/")
	day := ""
	if of, ok := strings.CutPrefix(id, "OID."); ok {
		cut := strings.LastIndexByte(of, '.')
		id, day = of[:cut], of[cut+1:]
	}
	i := f.items[id]
	if i == nil || i.gone {
		return notFound
	}
	if instead, ok := i.instead[day]; day != "" && ok && instead == nil {
		return notFound
	}
	if action == "instances" {
		query := r.URL.Query()
		from, _ := time.Parse(time.RFC3339, query.Get("startDateTime"))
		to, _ := time.Parse(time.RFC3339, query.Get("endDateTime"))
		out := []Props{}
		for _, day := range i.days(from, to) {
			out = append(out, worded(r, f.occurrence(i, day)))
		}
		return f.paged(r, out, "")
	}
	if action != "" {
		return f.respond(i, action)
	}
	if r.Method == http.MethodGet {
		return answer(http.StatusOK, worded(r, f.shown(i, strings.Contains(r.URL.Query().Get("$expand"), "exceptionOccurrences"))))
	}
	if f.readOnly {
		return denied
	}
	if wanted := r.Header.Get("If-Match"); f.s.behaviour.HeedsIfMatch && wanted != "" && wanted != i.etag() {
		return refusal(http.StatusPreconditionFailed, "ErrorIrresolvableConflict")
	}
	is := func() Props {
		if day != "" {
			return f.occurrence(i, day)
		}
		return f.shown(i, false)
	}
	was := is()
	switch r.Method {
	case http.MethodDelete:
		f.s.tell(was, nil, nil, day)
		if day != "" {
			f.patchOccurrence(i, day, nil)
		} else {
			f.remove(id)
		}
		return davtest.Answer{Status: http.StatusNoContent}
	case http.MethodPatch:
		var props Props
		if err := json.Unmarshal(body, &props); err != nil {
			return refusal(http.StatusBadRequest, "invalidRequest")
		}
		if day != "" {
			f.patchOccurrence(i, day, props)
		} else {
			f.put(id, props)
		}
		f.s.tell(was, is(), props, day)
		return answer(http.StatusOK, worded(r, is()))
	}
	return refusal(http.StatusMethodNotAllowed, "invalidRequest")
}

// respond answers an invitation. One that is declined leaves the calendar.
func (f *Folder) respond(i *item, action string) davtest.Answer {
	response := map[string]string{"accept": "accepted", "tentativelyAccept": "tentativelyAccepted", "decline": "declined"}[action]
	if response == "" {
		return notFound
	}
	if response == "declined" {
		f.remove(i.id)
	} else {
		i.props["responseStatus"] = map[string]any{"response": response}
		f.touch(i)
	}
	return davtest.Answer{Status: http.StatusAccepted}
}
