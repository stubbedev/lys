package peer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
)

// others is a tool.Peers with one session, x.
type others struct{ told []string }

func (*others) List(context.Context) ([]tool.Peer, error) {
	return []tool.Peer{{ID: "x", Title: "The API", State: tool.PeerWorks}}, nil
}

func (*others) Find(_ context.Context, id agentsapi.SessionID) (tool.Peer, error) {
	if id != "x" {
		return tool.Peer{}, errors.New("there is no such session")
	}
	return tool.Peer{ID: id, Title: "The API", State: tool.PeerWorks}, nil
}

func (o *others) Tell(_ context.Context, id agentsapi.SessionID, text string) error {
	o.told = append(o.told, string(id)+": "+text)
	return nil
}

func TestThereIsNoToolWithoutPeers(t *testing.T) {
	if set, err := Kit()(t.Context(), tool.Place{}); err != nil || len(set.Tools) > 0 {
		t.Errorf("there are %v, %v", set.Tools, err)
	}
}

func TestCalls(t *testing.T) {
	for name, tc := range map[string]struct {
		args, want, asked string
		told              int
	}{
		"list":           {`{"action":"list"}`, "x: The API, at work", "", 0},
		"tell":           {`{"action":"tell","id":"x","text":" Is it done? "}`, "The session x is told. It is at work.", "Tell the session “The API”:\nIs it done?", 1},
		"tell nobody":    {`{"action":"tell","text":"a"}`, "! name the session", "", 0},
		"tell a ghost":   {`{"action":"tell","id":"y","text":"a"}`, "! there is no such session", "", 0},
		"tell nothing":   {`{"action":"tell","id":"x","text":"\n"}`, "! there is nothing", "", 0},
		"tell too much":  {`{"action":"tell","id":"x","text":"` + strings.Repeat("a", maxText+1) + `"}`, "! the text is 16385 bytes long", "", 0},
		"no such action": {`{"action":"hug","id":"x"}`, "! ", "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			o := &others{}
			set, err := Kit()(t.Context(), tool.Place{Peers: o})
			if err != nil {
				t.Fatal(err)
			}
			got, asked := "", ""
			plan, err := set.Tools[0].Plan(t.Context(), json.RawMessage(tc.args))
			if err == nil {
				if len(plan.Claims) != 1 {
					t.Fatalf("it claims %+v", plan.Claims)
				}
				if plan.Claims[0].Effect != op.Read {
					asked = plan.Action
				}
				var out tool.Output
				out, err = plan.Run(t.Context(), nil)
				got = out.Text
			}
			if err != nil {
				got = "! " + err.Error()
			}
			if !strings.HasPrefix(got, tc.want) || asked != tc.asked || len(o.told) != tc.told {
				t.Errorf("it gives %q, asks %q and tells %q", got, asked, o.told)
			}
		})
	}
}
