package mcpserver

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/standing"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/lib/mediatype"
)

var _ tool.ContextServers = (*servers)(nil)

// recounting is how long more news of a server is waited for before it is
// asked what it offers then.
const recounting = 250 * time.Millisecond

// offers is how much a server offers.
type offers struct{ tools, prompts, resources int }

// count asks the server what it offers.
func (c *client) count(ctx context.Context) (offers, error) {
	tools, errTools := c.list(ctx)
	prompts, errPrompts := c.listPrompts(ctx)
	resources, errResources := c.listResources(ctx)
	return offers{len(tools), len(prompts), len(resources)}, errors.Join(unlessNone(errTools), unlessNone(errPrompts), errResources)
}

// follow counts what c, which runs by name, offers, again when it says that
// this changed, until it ends. One that nobody ended has failed.
func (s *servers) follow(name string, c *client) {
	for {
		s.counted(name, c)
		select {
		case <-c.news:
		case <-c.Done():
			s.drop(name, c, agentsapi.ServerFailed, "it ended: "+c.Err().Error())
			return
		case <-c.life.Done():
			return
		}
		select {
		case <-time.After(recounting):
		case <-c.Done():
		case <-c.life.Done():
		}
	}
}

func (s *servers) counted(name string, c *client) {
	found, err := c.count(c.life)
	if c.life.Err() != nil || c.ended() {
		return
	}
	c.mu.Lock()
	changed := c.offers != found
	c.offers = found
	c.mu.Unlock()
	problem := ""
	if err != nil {
		problem = "list what it offers: " + err.Error()
	}
	s.stands(name, c, agentsapi.ServerReady, problem)
	if changed {
		s.place.Host.ServersChanged()
	}
}

func (c *client) offered() offers {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.offers
}

// standing is how the server called name stands in this session.
func (s *servers) standing(name string) standing.Standing {
	at := s.board.Of(name)
	if s.place.Off(name) {
		at.State, at.Problem = agentsapi.ServerOff, ""
	}
	return at
}

// States implements tool.ContextServers.
func (s *servers) States(ctx context.Context) ([]agentsapi.ContextServer, error) {
	named, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]agentsapi.ContextServer, len(named))
	for i, one := range named {
		at := s.standing(one.name)
		out[i] = agentsapi.ContextServer{Name: one.name, State: at.State, Problem: at.Problem, Since: at.Since, Remote: one.transport() != overPipes}
		if at.State == agentsapi.ServerIdle {
			if _, err := s.known(ctx, one.name); err != nil {
				out[i].Problem = err.Error()
			}
		}
		if c := s.runs(one.name); c != nil {
			has := c.offered()
			out[i].Tools, out[i].Prompts, out[i].Resources = has.tools, has.prompts, has.resources
		}
	}
	return out, nil
}

// runs is the server called name while it runs and is not off, nil otherwise.
func (s *servers) runs(name string) *client {
	c, _ := s.look(name)
	if c == nil || c.ended() || s.place.Off(name) {
		return nil
	}
	return c
}

// Restart implements tool.Servers. The user is asked to sign in when the server
// wants that.
func (s *servers) Restart(ctx context.Context, name string, allows tool.Allows) error {
	w, err := s.again(ctx, name)
	if err != nil {
		return err
	}
	if err := allows(ctx, tool.Plan{Action: "Reconnect " + name, Claims: w.claims()}); err != nil {
		return err
	}
	s.end(name)
	return s.use(ctx, w, func(context.Context, *client) error { return nil })
}

// again is the server called name, which the user let start or that runs as it
// would be started.
func (s *servers) again(ctx context.Context, name string) (wanted, error) {
	w, err := s.want(ctx, name)
	if err != nil {
		return w, err
	}
	if c := s.runs(name); c != nil && c.digest == w.digest {
		w.start.Known = true
	}
	return w, w.let()
}

// end ends the server called name if it runs.
func (s *servers) end(name string) {
	s.changing.Lock()
	defer s.changing.Unlock()
	if c, _ := s.look(name); c != nil {
		s.drop(name, c, agentsapi.ServerIdle, "")
	}
}

// Switched implements tool.Servers.
func (s *servers) Switched(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.place.Off(name) {
		return
	}
	s.beside.Go(func() { s.end(name) })
}

// Resources implements tool.ContextServers. Why a server does not list them is
// told where it stands.
func (s *servers) Resources(ctx context.Context) ([]agentsapi.Resource, error) {
	named, err := s.load()
	if err != nil {
		return nil, err
	}
	found := make([][]agentsapi.Resource, len(named))
	var all sync.WaitGroup
	for i, one := range named {
		c := s.runs(one.name)
		if c == nil {
			continue
		}
		all.Go(func() {
			resources, err := c.listResources(ctx)
			if err != nil {
				if ctx.Err() == nil {
					s.stands(one.name, c, agentsapi.ServerReady, "list its resources: "+err.Error())
				}
				return
			}
			for _, r := range resources {
				found[i] = append(found[i], agentsapi.Resource{Server: one.name, URI: r.URI, Name: plainly(r.Name, maxText), MIME: r.MIME})
			}
		})
	}
	all.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	return slices.Concat(found...), nil
}

// Read implements tool.ContextServers.
func (s *servers) Read(ctx context.Context, server, uri string, allows tool.Allows) (agentsapi.File, error) {
	w, err := s.again(ctx, server)
	if err != nil {
		return agentsapi.File{}, err
	}
	if uri == "" || !utf8.ValidString(uri) {
		return agentsapi.File{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%q names no resource", uri)
	}
	if err := allows(ctx, tool.Plan{Action: "Read " + uri + " of " + server, Claims: w.claims(w.reads())}); err != nil {
		return agentsapi.File{}, err
	}
	c := s.runs(server)
	if c == nil {
		return agentsapi.File{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the MCP server %s does not run", server)
	}
	parts, err := c.read(ctx, uri)
	if err != nil {
		return agentsapi.File{}, agentsapi.Errorf(agentsapi.CodeInvalid, "read %s of the MCP server %s: %v", uri, server, err)
	}
	return fileOf(uri, parts)
}

// fileOf is the resource at uri as one file: what a server sends in several
// parts is that only when all are text.
func fileOf(uri string, parts []resource) (agentsapi.File, error) {
	f := agentsapi.File{Name: uri, MIME: mediatype.Text}
	switch {
	case len(parts) == 1 && len(parts[0].Blob) > 0:
		f.MIME, f.Data = cmp.Or(parts[0].MIME, mediatype.Bytes), parts[0].Blob
	case slices.ContainsFunc(parts, func(r resource) bool { return len(r.Blob) > 0 }):
		return agentsapi.File{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%s holds %d files; read them one by one", uri, len(parts))
	default:
		texts := make([]string, len(parts))
		for i, r := range parts {
			texts[i] = r.Text
		}
		if len(parts) == 1 {
			f.MIME = cmp.Or(parts[0].MIME, f.MIME)
		}
		f.Data = []byte(strings.ToValidUTF8(strings.Join(texts, "\n\n"), "\uFFFD"))
	}
	if len(f.Data) > agentsapi.MaxFile {
		return agentsapi.File{}, agentsapi.Errorf(agentsapi.CodeInvalid, "%s is larger than %d MiB", uri, agentsapi.MaxFile>>20)
	}
	return f, nil
}
