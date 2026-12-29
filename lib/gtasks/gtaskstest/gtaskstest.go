// Package gtaskstest is a Google Tasks service in memory, for the tests of
// what syncs with it. It fails when it is told to, changes tasks under its
// client, and forgets the ones that were deleted.
package gtaskstest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/mediatype"
)

// root is the path that everything is below.
const root = "/tasks/v1"

// Behaviour is what sets servers apart.
type Behaviour struct {
	// Auth lets requests in; nil lets in everyone.
	Auth davtest.Auth
	// Page is how many tasks one answer holds, 0 for as many as are asked
	// for.
	Page int
	// HeedsIfMatch is a server that refuses a change of another version
	// than the one named, which Google does not promise.
	HeedsIfMatch bool
	// Exclusive is a server that does not tell of what was updated at the
	// very time that is asked from.
	Exclusive bool
}

// Props are a task, or a part of one, as JSON has it.
type Props map[string]any

// Server is a service. Its methods may be called while it serves.
type Server struct {
	davtest.Front

	mu        sync.Mutex
	behaviour Behaviour
	lists     map[string]*List
	revision  int
}

// List is a task list.
type List struct {
	s        *Server
	name     string
	readOnly bool
	tasks    map[string]Props
}

// Start runs a service on this machine until the test ends.
func Start(t testing.TB, b Behaviour) *Server {
	t.Helper()
	s := &Server{behaviour: b, lists: map[string]*List{}}
	s.Listen(t, s)
	return s
}

// Root is the address that stands in for Google's.
func (s *Server) Root() *url.URL { return s.URL(root) }

// Add makes a list, which is called as its ID.
func (s *Server) Add(id string) *List {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.add(id, id)
}

func (s *Server) add(id, name string) *List {
	l := &List{s: s, name: name, tasks: map[string]Props{}}
	s.lists[id] = l
	return l
}

// Names are what the lists are called, by ID.
func (s *Server) Names() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for id, l := range s.lists {
		out[id] = l.name
	}
	return out
}

// SetReadOnly has the service refuse every change to the list, or take them
// again.
func (l *List) SetReadOnly(readOnly bool) {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	l.readOnly = readOnly
}

// Put gives the task id props as another client would, and makes it if it is
// not there.
func (l *List) Put(id string, props Props) {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	l.put(id, props)
}

// Delete removes a task as another client would.
func (l *List) Delete(id string) { l.Put(id, Props{"deleted": true}) }

// Forget drops what is left of the tasks that were deleted.
func (l *List) Forget() {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	maps.DeleteFunc(l.tasks, func(_ string, t Props) bool { return gone(t) })
}

// Tasks are the tasks by ID.
func (l *List) Tasks() map[string]Props {
	l.s.mu.Lock()
	defer l.s.mu.Unlock()
	out := map[string]Props{}
	for id, t := range l.tasks {
		if !gone(t) {
			out[id] = maps.Clone(t)
		}
	}
	return out
}

func gone(t Props) bool { return t["deleted"] == true }

func (l *List) put(id string, props Props) Props {
	l.s.revision++
	t := maps.Clone(l.tasks[id])
	if t == nil || gone(t) {
		t = Props{"id": id, "status": "needsAction"}
	}
	maps.Copy(t, props)
	t["etag"] = strconv.Quote(strconv.Itoa(l.s.revision))
	// Several changes are made in each second.
	t["updated"] = time.Date(2026, 12, 1, 9, 0, l.s.revision/3, 0, time.UTC).Format("2006-01-02T15:04:05.000Z")
	if due, ok := t["due"].(string); ok {
		t["due"] = due[:len(time.DateOnly)] + "T00:00:00.000Z"
	}
	maps.DeleteFunc(t, func(_ string, value any) bool { return value == nil })
	l.tasks[id] = t
	return t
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

// Refusal is what Google answers with to a request it refuses for a reason.
func Refusal(code int, reason string) []byte {
	return answer(code, Props{"error": Props{"code": code, "errors": []Props{{"reason": reason}}}}).Body
}

func refusal(code int, reason string) davtest.Answer {
	return davtest.Answer{Status: code, Header: map[string]string{"Content-Type": mediatype.JSON}, Body: Refusal(code, reason)}
}

func (s *Server) answer(r *http.Request, body []byte) davtest.Answer {
	path := strings.TrimPrefix(r.URL.Path, root)
	var props Props
	if len(body) > 0 {
		if err := json.Unmarshal(body, &props); err != nil {
			return refusal(http.StatusBadRequest, "parseError")
		}
	}
	if id, ok := strings.CutPrefix(path, "/users/@me/lists"); ok {
		return s.listed(r, strings.TrimPrefix(id, "/"), props)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/lists/"), "/")
	l := s.lists[parts[0]]
	if l == nil || len(parts) < 2 || parts[1] != "tasks" {
		return refusal(http.StatusNotFound, "notFound")
	}
	if l.readOnly && r.Method != http.MethodGet {
		return refusal(http.StatusForbidden, "forbidden")
	}
	if len(parts) == 2 {
		if r.Method == http.MethodPost {
			return answer(http.StatusOK, l.put("task"+strconv.Itoa(s.revision+1), props))
		}
		return s.paged(r, l.list(r.URL.Query()))
	}
	t := l.tasks[parts[2]]
	if t == nil {
		return refusal(http.StatusNotFound, "notFound")
	}
	if wanted := r.Header.Get("If-Match"); s.behaviour.HeedsIfMatch && wanted != "" && wanted != t["etag"] {
		return refusal(http.StatusPreconditionFailed, "conditionNotMet")
	}
	switch r.Method {
	case http.MethodGet:
		return answer(http.StatusOK, t)
	case http.MethodPatch:
		return answer(http.StatusOK, l.put(parts[2], props))
	case http.MethodDelete:
		l.put(parts[2], Props{"deleted": true})
		return davtest.Answer{Status: http.StatusNoContent}
	}
	return refusal(http.StatusMethodNotAllowed, "httpMethodNotAllowed")
}

// listed answers a request for the lists, or for one of them.
func (s *Server) listed(r *http.Request, id string, props Props) davtest.Answer {
	said := func(id string) Props { return Props{"id": id, "title": s.lists[id].name} }
	name, _ := props["title"].(string)
	if id == "" {
		if r.Method == http.MethodPost {
			id = "list" + strconv.Itoa(len(s.lists))
			s.add(id, name)
			return answer(http.StatusOK, said(id))
		}
		out := []Props{}
		for _, id := range slices.Sorted(maps.Keys(s.lists)) {
			out = append(out, said(id))
		}
		return s.paged(r, out)
	}
	if s.lists[id] == nil {
		return refusal(http.StatusNotFound, "notFound")
	}
	if r.Method == http.MethodDelete {
		delete(s.lists, id)
		return davtest.Answer{Status: http.StatusNoContent}
	}
	s.lists[id].name = name
	return answer(http.StatusOK, said(id))
}

func (l *List) list(query url.Values) []Props {
	var out []Props
	from, _ := time.Parse(time.RFC3339, query.Get("updatedMin"))
	for _, t := range l.tasks {
		updated, err := time.Parse(time.RFC3339, fmt.Sprint(t["updated"]))
		if err != nil {
			panic(err)
		}
		switch {
		case gone(t) && query.Get("showDeleted") != "true",
			t["status"] == "completed" && query.Get("showCompleted") == "false",
			t["hidden"] == true && query.Get("showHidden") != "true",
			updated.Before(from), l.s.behaviour.Exclusive && updated.Equal(from):
		default:
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Props) int { return cmp.Compare(fmt.Sprint(a["id"]), fmt.Sprint(b["id"])) })
	return out
}

// paged answers with one page of values.
func (s *Server) paged(r *http.Request, values []Props) davtest.Answer {
	query := r.URL.Query()
	skip, _ := strconv.Atoi(query.Get("pageToken"))
	size, _ := strconv.Atoi(query.Get("maxResults"))
	if s.behaviour.Page > 0 {
		size = s.behaviour.Page
	}
	values = values[min(skip, len(values)):]
	out := Props{"items": values[:min(size, len(values))]}
	if len(values) > size {
		out["nextPageToken"] = strconv.Itoa(skip + size)
	}
	return answer(http.StatusOK, out)
}
