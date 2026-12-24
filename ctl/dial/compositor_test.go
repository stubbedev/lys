package dial

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
)

// asked is what `noun do` says when it asks lys-wm for the outputs.
func asked(t *testing.T) error {
	t.Helper()
	on := Compositor(func(c *wmclient.Client) *wmclient.Client { return c })
	noun := op.Noun{Name: "noun", Declare: func() []op.Operation {
		return []op.Operation{op.New(on, op.Spec[*wmclient.Client, op.None, []wmipc.Output]{
			Verb: "do",
			Run: func(ctx context.Context, c *wmclient.Client, _ op.None) ([]wmipc.Output, error) {
				return c.Outputs(ctx)
			},
		})}
	}}
	_, err := noun.Operations()[0].Call().Run(t.Context())
	return err
}

func TestWhatTheErrorsOfLysWMMean(t *testing.T) {
	fake := lyswmtest.Start(t)
	if err := asked(t); err != nil {
		t.Fatalf("a lys-wm that answers: %v", err)
	}
	for _, tc := range []struct {
		with error
		want op.Kind
	}{
		{errors.New("not now"), op.Refused},
		{wmipc.ErrNoOutputLit, op.Refused},
		{wmipc.ErrInvalid, op.Misused},
		{wmipc.NotFound("no window 7"), op.Failed},
		{wmipc.ErrUnknownRequest, op.Failed},
		{wmipc.ErrLayoutStale, op.Failed},
	} {
		fake.Reject(wmipc.KindOutputs, tc.with)
		if err := asked(t); op.KindOf(err) != tc.want {
			t.Errorf("%v: got %v of kind %d, want %d", tc.with, err, op.KindOf(err), tc.want)
		}
	}
	fake.Answer(wmipc.KindOutputs, fmt.Sprintf(`{"version":%d,"error":"bad request"}`, wmipc.Version-1))
	if err := asked(t); op.KindOf(err) != op.OtherVersion {
		t.Errorf("a lys-wm of another version: got %v of kind %d, want %d", err, op.KindOf(err), op.OtherVersion)
	}
}

func TestWithoutOneLysWMThereIsNothingToAsk(t *testing.T) {
	runtime := sockdir.Dir(t)
	t.Setenv(xdg.RuntimeDirEnv, runtime)
	t.Setenv(wmipc.SocketEnv, "")
	if err := asked(t); op.KindOf(err) != op.NotRunning {
		t.Errorf("no socket: got %v of kind %d, want %d", err, op.KindOf(err), op.NotRunning)
	}
	if err := os.Mkdir(filepath.Join(runtime, wmipc.Program), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.sock", "b.sock"} {
		if err := os.WriteFile(filepath.Join(runtime, wmipc.Program, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := asked(t); op.KindOf(err) != op.Failed {
		t.Errorf("two sockets: got %v of kind %d, want %d", err, op.KindOf(err), op.Failed)
	}
	t.Setenv(wmipc.SocketEnv, filepath.Join(runtime, "gone.sock"))
	if err := asked(t); op.KindOf(err) != op.NotRunning {
		t.Errorf("a socket that is gone: got %v of kind %d, want %d", err, op.KindOf(err), op.NotRunning)
	}
}
