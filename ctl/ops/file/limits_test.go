package file

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestAFilePastTheLimitsIsNotThere(t *testing.T) {
	const (
		unknown = "the fake service: unknown path: /home/ann/work"
		whole   = "the fake service: /home/ann holds files that are not to be reached"
	)
	denied := opstest.Denied{op.Path: {"/home/ann/work", "/home/ann/old", "/srv/photos"}, op.App: {"gimp"}}
	for _, tc := range []struct {
		opstest.Case
		did []string
	}{
		{Verb: "search", Args: `{"word":["tax"]}`, Want: `[{"path":"/home/ann/tax 2025.ods","folder":false,"recent":true}]`, did: []string{"search tax in  1000 false"}},
		{Verb: "search", Args: `{"word":["tax"],"in":"/home/ann/work"}`, Fails: unknown},
		{Verb: "list", Args: `{"location":"/home/ann/work"}`, Fails: unknown},
		{Verb: "list", Args: `{"location":"file:///home/ann/%77ork"}`, Fails: unknown},
		{Verb: "list", Args: `{"location":"/srv"}`, Want: `[{"name":"report.pdf","location":"/srv/report.pdf","folder":false,"link":false,"size":3145728,"modified":"2026-03-04T12:00:00Z"}]`, did: []string{"list /srv password "}},
		{Verb: "read", Args: `{"location":"/srv/../home/ann/work"}`, Fails: unknown},
		{Verb: "read", Args: `{"location":"/srv/a"}`, Want: `{"location":"/srv/a","size":9,"text":"notes\n"}`, did: []string{"read /srv/a 0 0 password "}},
		{Verb: "write", Args: `{"path":"/srv/../home/ann/work","text":"a"}`, Fails: unknown},
		{Verb: "write", Args: `{"path":"/srv/a","text":"a"}`, Want: `{"path":"/srv/a","bytes":1}`, did: []string{`write /srv/a "a"`}},
		{Verb: "open", Args: `{"target":["/home/ann/work"]}`, Fails: unknown},
		{Verb: "open", Args: `{"target":["file:/home/ann/%77ork"]}`, Fails: unknown},
		{Verb: "open", Args: `{"target":["https://example.org"],"app":"gimp"}`, Fails: "the fake service: unknown app: gimp"},
		{Verb: "open", Args: `{"target":["https://example.org"]}`, Want: `[{"target":"https://example.org","app":"viewer"}]`, did: []string{"open https://example.org with viewer"}},
		{Verb: "reveal", Args: `{"path":["/srv/a","/home/ann/work"]}`, Fails: unknown},
		{Verb: "copy", Args: `{"file":["/home/ann/work"],"to":"/tmp"}`, Fails: unknown},
		{Verb: "copy", Args: `{"file":["/home/ann"],"to":"/tmp"}`, Fails: whole},
		{Verb: "copy", Args: `{"file":["/tmp/a"],"to":"/home/ann/work"}`, Fails: unknown},
		{Verb: "move", Args: `{"file":["/tmp/work"],"to":"/home/ann"}`, Fails: unknown},
		{Verb: "move", Args: `{"file":["/tmp/ann"],"to":"/home"}`, Fails: whole},
		{Verb: "move", Args: `{"file":["sftp://host/srv/a"],"to":"/tmp"}`, Want: `{"to":"/tmp","files":["sftp://host/srv/a"],"skipped":[]}`, did: []string{"move [sftp://host/srv/a] to /tmp keep-both password "}},
		{Verb: "trash", Args: `{"path":["/home/ann"]}`, Fails: whole},
		{Verb: "trash", Args: `{"path":["/home/ann/work"]}`, Fails: unknown},
		{Verb: "list-trash", Want: `[{"name":"notes.txt","path":"/home/ann/notes.txt","trashed":"2026-03-04T12:00:00Z","trash":"/home/ann/.local/share/Trash"}]`},
		{Verb: "restore", Args: `{"file":["notes.2.txt"]}`, Fails: `the fake service: no trashed file is called "notes.2.txt"`},
		{Verb: "restore", Args: `{"file":["notes.txt"]}`, Want: `{"paths":["/home/ann/notes.txt"]}`, did: []string{"restore notes.txt"}},
	} {
		f := newFakes()
		tc.Denied = denied
		tc.Run(t, noun(clitest.Service[files](f.files), clitest.Service[drives](f.drives)))
		if !slices.Equal(f.did(), tc.did) {
			t.Errorf("%s %s did %q, want %q", tc.Verb, tc.Args, f.did(), tc.did)
		}
	}
}

func TestTheTrashIsNotEmptiedOfFilesPastTheLimits(t *testing.T) {
	const refused = "the fake service: the trash holds files that are not to be reached"
	for _, tc := range []struct {
		denied string
		fails  string
		want   string
		did    []string
	}{
		{denied: "/home/ann/work", fails: refused},
		{denied: "/home/ann/notes.txt/deeper", fails: refused},
		{denied: "/media/stick", fails: refused},
		{denied: "/srv", want: `{"files":3}`, did: []string{"empty"}},
	} {
		f := newFakes()
		opstest.Case{Denied: opstest.Denied{op.Path: {tc.denied}}, Verb: "empty-trash", Want: tc.want, Fails: tc.fails}.Run(t, noun(clitest.Service[files](f.files), clitest.Service[drives](f.drives)))
		if !slices.Equal(f.did(), tc.did) {
			t.Errorf("without %s it did %q, want %q", tc.denied, f.did(), tc.did)
		}
	}
}

type manyFiles struct{ fakeFiles }

func (*manyFiles) Search(_ context.Context, q Query) ([]Found, error) {
	found := make([]Found, q.Limit)
	for i := range found {
		found[i].Path = "/" + strconv.Itoa(i)
	}
	return found, nil
}

func TestASearchWithinLimitsFindsAsManyAsItIsAskedFor(t *testing.T) {
	limits := func(_ op.Scope, name string) bool { return len(name) != len("/5") }
	found, err := limited{files: &manyFiles{}, limits: limits}.Search(t.Context(), Query{Limit: 3})
	if want := []Found{{Path: "/10"}, {Path: "/11"}, {Path: "/12"}}; err != nil || !slices.Equal(found, want) {
		t.Errorf("found %+v, %v, want %+v", found, err, want)
	}
}
