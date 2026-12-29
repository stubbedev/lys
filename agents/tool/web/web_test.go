package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/publicnet"
	"github.com/stubbedev/lys/lib/retryafter"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
)

const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

type host struct {
	tool.Host
	blind bool
	notes *[]string
}

func (h host) Note(text string) { *h.notes = append(*h.notes, text) }

func (h host) Blind() bool { return h.blind }

// resolved are the addresses of the hosts in the tests, all of which one
// server answers for.
var resolved = map[string]string{
	"page.example": "93.184.215.14", "other.example": "93.184.215.15", "inside.example": "192.168.1.1", "rebinds.example": "::ffff:127.0.0.1",
	"localhost": "127.0.0.1", "10.0.0.7": "10.0.0.7", "nas.local": "192.168.1.2",
	"api.search.brave.com": "93.184.215.16", "api.tavily.com": "93.184.215.17", "search.example": "192.168.1.3",
}

type browser struct {
	*testing.T
	tools   tool.Set
	scratch string
	asked   []string
	config  string
	notes   []string
}

func (b *browser) write(file string) {
	b.Helper()
	if err := os.MkdirAll(filepath.Dir(b.config), 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(b.config, []byte(file), 0o600); err != nil {
		b.Fatal(err)
	}
}

func open(t *testing.T, blind bool, handler http.HandlerFunc) *browser {
	t.Helper()
	return searching(t, "", blind, handler)
}

// searching is a browser of a user whose search providers are as the file
// says, "" for none.
func searching(t *testing.T, file string, blind bool, handler http.HandlerFunc) *browser {
	t.Helper()
	b := &browser{T: t, scratch: t.TempDir()}
	config := t.TempDir()
	env := func(name string) string { return map[string]string{xdg.ConfigHomeEnv: config}[name] }
	if file != "" {
		b.config = filepath.Join(config, agentsapi.Program, searchFile)
		b.write(file)
	}
	network := func(allow publicnet.Policy) *http.Transport {
		dial := func(_ context.Context, _, address string) (net.Conn, error) {
			name, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			b.asked = append(b.asked, address)
			at, ok := resolved[name]
			if !ok {
				return nil, fmt.Errorf("no host %s", name)
			}
			if err := publicnet.Control(allow)("tcp", netip.AddrPortFrom(netip.MustParseAddr(at), 80).String(), nil); err != nil {
				return nil, err
			}
			here, there := net.Pipe()
			server := &http.Server{Handler: handler, ReadHeaderTimeout: patience}
			ln := &one{conn: there, closed: make(chan struct{})}
			go func() { _ = server.Serve(ln) }()
			t.Cleanup(func() { _ = server.Close() })
			return here, nil
		}
		return &http.Transport{DialContext: dial, DialTLSContext: dial, DisableKeepAlives: true}
	}
	set, err := Kit(network, env, func(_ context.Context, attrs map[string]string) (string, error) {
		if attrs[nameAttribute] == "poor" {
			return "", client.ErrNoPassword
		}
		return attrs[client.SchemaAttribute] + "/" + attrs[nameAttribute], nil
	})(t.Context(), tool.Place{Scratch: b.scratch, Host: host{blind: blind, notes: &b.notes}})
	if err != nil {
		t.Fatal(err)
	}
	b.tools = set
	return b
}

// one is a listener with one connection.
type one struct {
	conn   net.Conn
	taken  bool
	closed chan struct{}
}

func (o *one) Accept() (net.Conn, error) {
	if !o.taken {
		o.taken = true
		return o.conn, nil
	}
	<-o.closed
	return nil, net.ErrClosed
}

func (o *one) Close() error {
	select {
	case <-o.closed:
	default:
		close(o.closed)
	}
	return nil
}

func (o *one) Addr() net.Addr { return &net.TCPAddr{} }

func (b *browser) plan(args fetchArgs) (tool.Plan, error) {
	b.Helper()
	return b.planned("fetch", args)
}

func (b *browser) planned(name string, args any) (tool.Plan, error) {
	b.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		b.Fatal(err)
	}
	found, err := b.tools.Find(name)
	if err != nil {
		b.Fatal(err)
	}
	return found.Plan(b.Context(), data)
}

func (b *browser) fetch(args fetchArgs) (tool.Output, error) {
	b.Helper()
	plan, err := b.plan(args)
	if err != nil {
		return tool.Output{}, err
	}
	return plan.Run(b.Context(), func(string) {})
}

func TestEachHostIsAskedAbout(t *testing.T) {
	b := open(t, false, nil)
	for _, tc := range []struct {
		args fetchArgs
		rule string
		each bool
	}{
		{fetchArgs{URL: "https://page.example/a?b=c#d"}, "fetch_page.example", false},
		{fetchArgs{URL: "HTTPS://Page.Example.:443/"}, "fetch_page.example", false},
		{fetchArgs{URL: "http://page.example:8080/"}, "fetch_page.example:8080", false},
		{fetchArgs{URL: "https://bücher.example/"}, "fetch_xn--bcher-kva.example", false},
		{fetchArgs{URL: "https://github.com/a/b/blob/main/c/d.go"}, "fetch_raw.githubusercontent.com", false},
		{fetchArgs{URL: "https://93.184.215.14/"}, "fetch_93.184.215.14", false},
		{fetchArgs{URL: "http://localhost:3000"}, "fetch_localhost:3000", true},
		{fetchArgs{URL: "http://a.localhost"}, "fetch_a.localhost", true},
		{fetchArgs{URL: "http://127.0.0.1"}, "fetch_127.0.0.1", true},
		{fetchArgs{URL: "http://[::ffff:127.0.0.1]"}, "fetch_127.0.0.1", true},
		{fetchArgs{URL: "http://[::1]:80"}, "fetch_[::1]", true},
		{fetchArgs{URL: "http://169.254.169.254/latest"}, "fetch_169.254.169.254", true},
		{fetchArgs{URL: "http://nas.local"}, "fetch_nas.local", true},
		{fetchArgs{URL: "http://router"}, "fetch_router", true},
		{fetchArgs{URL: "https://page.example", Local: true}, "fetch_page.example", true},
	} {
		plan, err := b.plan(tc.args)
		if err != nil {
			t.Errorf("%+v: %v", tc.args, err)
			continue
		}
		if c := plan.Claims[0]; len(plan.Claims) != 1 || c.Rule != tc.rule || c.EachTime != tc.each || c.Effect != op.Destructive {
			t.Errorf("%+v claims %+v", tc.args, plan.Claims)
		}
	}
	if len(b.asked) > 0 {
		t.Errorf("a plan looked up %v", b.asked)
	}
}

func TestWhatIsNoAddressToFetch(t *testing.T) {
	b := open(t, false, nil)
	for _, url := range []string{"", "page.example", "file:///etc/passwd", "ftp://page.example", urischeme.HTTPS, "https://.", "https://a:b@page.example", "javascript:alert(1)", "https://a b/", "https://page.example/" + strings.Repeat("a", maxURL)} {
		if _, err := b.plan(fetchArgs{URL: url}); err == nil {
			t.Errorf("%.40q is fetched", url)
		}
	}
	if _, err := b.plan(fetchArgs{URL: "https://page.example", Format: "pdf"}); err == nil {
		t.Error("an unknown format is taken")
	}
}

func TestOnlyTheHostThatWasAllowedIsReached(t *testing.T) {
	serve := func(w http.ResponseWriter, r *http.Request) {
		if to := r.URL.Query().Get("to"); to != "" {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		fmt.Fprint(w, "here")
	}
	for _, tc := range []struct {
		args  fetchArgs
		want  string
		asked int
	}{
		{fetchArgs{URL: "http://page.example"}, "here", 1},
		{fetchArgs{URL: "http://page.example/?to=/b"}, "here", 2},
		{fetchArgs{URL: "http://page.example/?to=http://other.example/x"}, "redirects to http://other.example/x", 1},
		{fetchArgs{URL: "http://page.example/?to=http://page.example:81/"}, "redirects to http://page.example:81/", 1},
		{fetchArgs{URL: "http://page.example/?to=http://localhost/"}, "redirects to http://localhost/", 1},
		{fetchArgs{URL: "http://page.example/?to=file:///etc/passwd"}, "what is not fetched", 1},
		{fetchArgs{URL: "http://page.example/?to=http://a:b@page.example/"}, "what is not fetched", 1},
		{fetchArgs{URL: "http://inside.example"}, "set local", 1},
		{fetchArgs{URL: "http://rebinds.example"}, "set local", 1},
		{fetchArgs{URL: "http://inside.example", Local: true}, "here", 1},
		{fetchArgs{URL: "http://localhost"}, "here", 1},
		{fetchArgs{URL: "http://10.0.0.7"}, "here", 1},
		{fetchArgs{URL: "http://none.example"}, "no host none.example", 1},
	} {
		b := open(t, false, serve)
		out, err := b.fetch(tc.args)
		got := out.Text
		if err != nil {
			got = "error: " + err.Error()
		}
		if !strings.Contains(got, tc.want) || (err == nil) != (tc.want == "here") || len(b.asked) != tc.asked {
			t.Errorf("%+v gives %q over %v, want %q", tc.args, got, b.asked, tc.want)
		}
	}
	b := open(t, false, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/again", http.StatusFound) })
	if _, err := b.fetch(fetchArgs{URL: "http://page.example"}); err == nil || len(b.asked) != maxRedirects {
		t.Errorf("an endless redirect: %v after %d", err, len(b.asked))
	}
}

func TestWhatIsMadeOfAnAnswer(t *testing.T) {
	page := "<title>T</title><p>Say <b>it</b></p>"
	for name, tc := range map[string]struct {
		kind, body string
		format     format
		want       string
	}{
		"a page":                     {mediatype.HTML, page, "", "# T\n\nSay **it**"},
		"a page as text":             {mediatype.HTML, page, asText, "T\n\nSay it"},
		"a page as it is":            {mediatype.HTML, page, asHTML, page},
		"a page of no type":          {"", "<!DOCTYPE html>" + page, "", "# T\n\nSay **it**"},
		"text in Latin 1":            {"text/plain; charset=iso-8859-1", "caf\xe9", "", "café"},
		"JSON":                       {mediatype.JSON, `{"a":[1]}`, "", "{\n  \"a\": [\n    1\n  ]\n}"},
		"JSON that is none":          {mediatype.JSON, `{"a":`, "", `{"a":`},
		"a program":                  {"application/javascript", "let a", "", "let a"},
		"a page made in the browser": {mediatype.HTML, "<script>x</script>", "", "http://page.example/f.bin holds no text. It may be a page that is made by a program in the browser."},
	} {
		b := open(t, false, func(w http.ResponseWriter, _ *http.Request) {
			w.Header()["Content-Type"] = []string{tc.kind}
			fmt.Fprint(w, tc.body)
		})
		if out, err := b.fetch(fetchArgs{URL: "http://page.example/f.bin", Format: tc.format}); err != nil || out.Text != tc.want {
			t.Errorf("%s gives %q, %v, want %q", name, out.Text, err, tc.want)
		}
	}
}

func TestWhatIsNoTextOrLongIsKept(t *testing.T) {
	long := strings.Repeat("0123456789", maxShown/10+1)
	for name, tc := range map[string]struct {
		body   string
		blind  bool
		shown  string
		kept   string
		ending string
	}{
		"an archive":               {body: "PK\x03\x04\x00\xff", shown: "is no text but application/zip, 6 bytes long", kept: "PK\x03\x04\x00\xff", ending: ".bin"},
		"a long text":              {body: long, shown: long[:shownOfLong] + "\n\n[These are the first 10000 of 50010 bytes.", kept: long, ending: ".txt"},
		"a picture nobody can see": {body: png, blind: true, shown: "is no text but image/png", kept: png, ending: ".bin"},
	} {
		b := open(t, tc.blind, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, tc.body) })
		out, err := b.fetch(fetchArgs{URL: "http://page.example/..%2f/f.b/../i.bin"})
		if err != nil || !strings.Contains(out.Text, tc.shown) {
			t.Fatalf("%s gives %.80q, %v", name, out.Text, err)
		}
		file := out.Detail.Spilled
		data, err := os.ReadFile(file)
		if err != nil || string(data) != tc.kept || !strings.HasPrefix(file, b.scratch) || !strings.HasSuffix(file, tc.ending) || !strings.Contains(out.Text, file) {
			t.Errorf("%s is kept in %s, %v", name, file, err)
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s is open to others: %v %v", name, info.Mode(), err)
		}
	}
	b := open(t, false, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, png) })
	if out, err := b.fetch(fetchArgs{URL: "http://page.example/a.png"}); err != nil || len(out.Files) != 1 || string(out.Files[0].Data) != png {
		t.Errorf("a picture gives %+v, %v", out, err)
	}
}

func TestWhatFails(t *testing.T) {
	b := open(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/large" {
			_, _ = w.Write(make([]byte, maxBody+1))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, "<p>not <i>here</i>"+strings.Repeat(" long", 1000))
	})
	if _, err := b.fetch(fetchArgs{URL: "http://page.example/large"}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("a large answer: %v", err)
	}
	if _, err := b.fetch(fetchArgs{URL: "http://page.example/gone"}); err == nil || !strings.HasPrefix(err.Error(), "page.example answered 404 Not Found\nnot here long") || len(err.Error()) > maxRefusal+100 {
		t.Errorf("a page that is gone: %v", err)
	}
}

func TestAPartOfAPage(t *testing.T) {
	var lines []string
	for n := range 300 {
		lines = append(lines, fmt.Sprint("line ", n+1))
	}
	lines[9] = strings.Repeat("a", 2*maxLine) + " needle " + strings.Repeat("b", 2*maxLine)
	many := strings.Repeat("hit\n", maxFound+5)
	for name, tc := range map[string]struct {
		body string
		args fetchArgs
		// want are its first and last words.
		first, last string
	}{
		"from an offset":       {strings.Join(lines, "\n"), fetchArgs{Offset: 20}, "    21\tline 21\n", "[80 lines more; go on with offset 220.]"},
		"a few":                {strings.Join(lines, "\n"), fetchArgs{Offset: 20, Limit: 2}, "    21\tline 21\n    22\tline 22\n", "offset 22.]"},
		"the first few":        {strings.Join(lines, "\n"), fetchArgs{Limit: 1}, "     1\tline 1\n", "offset 1.]"},
		"past the end":         {"a\nb", fetchArgs{Offset: 5}, "It has only 2 lines.", ""},
		"what matches":         {strings.Join(lines, "\n"), fetchArgs{Find: "^line (2|299)$"}, "     1\tline 1\n     2\tline 2\n     3\tline 3\n     4\tline 4\n--\n   297\tline 297\n", "   300\tline 300\n"},
		"matches beside":       {"x1\nx2\n3\n4", fetchArgs{Find: "x"}, "     1\tx1\n     2\tx2\n     3\t3\n     4\t4\n", ""},
		"matches past there":   {strings.Join(lines, "\n"), fetchArgs{Find: "line 2$|line 50", Offset: 5}, "    48\tline 48\n", "    52\tline 52\n"},
		"nothing that matches": {"a\nb", fetchArgs{Find: "c"}, "None of its 2 lines from offset 0 on matches.", ""},
		"too many matches":     {many, fetchArgs{Find: "hit"}, "     1\thit\n", "[More lines match; go on with offset 60.]"},
	} {
		b := open(t, false, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, tc.body) })
		tc.args.URL = "http://page.example"
		if out, err := b.fetch(tc.args); err != nil || !strings.HasPrefix(out.Text, tc.first) || !strings.HasSuffix(out.Text, tc.last) {
			t.Errorf("%s gives %.200q, %v", name, out.Text, err)
		}
	}
	b := open(t, false, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, strings.Join(lines, "\n")) })
	if out, err := b.fetch(fetchArgs{URL: "http://page.example", Find: "needle"}); err != nil || !strings.Contains(out.Text, " needle ") || len(out.Text) > 2*maxLine {
		t.Errorf("a long line gives %.200q, %v", out.Text, err)
	}
	for _, args := range []fetchArgs{{Offset: -1}, {Limit: -1}, {Find: "("}} {
		args.URL = "http://page.example"
		if _, err := b.plan(args); err == nil {
			t.Errorf("%+v is taken", args)
		}
	}
}

func TestARefusalThatPassesIsAskedOnceMore(t *testing.T) {
	for name, tc := range map[string]struct {
		status, times int
		after, want   string
		asked         int
		took          time.Duration
	}{
		"too much, once":     {http.StatusTooManyRequests, 1, "", "here", 2, shortWait},
		"too much, for long": {http.StatusTooManyRequests, 9, "3", "answered 429", 2, 3 * time.Second},
		"too long a wait":    {http.StatusServiceUnavailable, 1, "3600", "asks to be left alone for 1h0m0s", 1, 0},
		"another refusal":    {http.StatusForbidden, 1, "1", "answered 403", 1, 0},
	} {
		synctest.Test(t, func(t *testing.T) {
			asked, began := 0, time.Now()
			b := open(t, false, func(w http.ResponseWriter, _ *http.Request) {
				if asked++; asked <= tc.times {
					w.Header().Set(retryafter.Header, tc.after)
					w.WriteHeader(tc.status)
					return
				}
				fmt.Fprint(w, "here")
			})
			out, err := b.fetch(fetchArgs{URL: "http://page.example"})
			got := out.Text
			if err != nil {
				got = err.Error()
			}
			if !strings.Contains(got, tc.want) || (err == nil) != (tc.want == "here") || asked != tc.asked || time.Since(began) != tc.took {
				t.Errorf("%s: %q after %d times in %v", name, got, asked, time.Since(began))
			}
		})
	}
}

func TestAHostThatDoesNotAnswerIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := open(t, false, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		if _, err := b.fetch(fetchArgs{URL: "http://page.example"}); err == nil || !strings.Contains(err.Error(), "did not answer in 1m0s") {
			t.Errorf("%v", err)
		}
	})
}

func TestNetRefusesTheUsersOwnMachine(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("it was reached") }))
	defer server.Close()
	if conn, err := Net(publicnet.Public).DialContext(t.Context(), "tcp", server.Listener.Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("it connected")
	}
}
