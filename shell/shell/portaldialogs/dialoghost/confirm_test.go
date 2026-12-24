package dialoghost

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

var toolAsker = portaldialogs.Caller{Handle: ":1.7/question", AppID: "claude-code"}

const mailBody = "To: a@b\nSubject: Hi\n\nHello\n\nAttachment: /tmp/a\n---\n- old\n+ new"

// decide asks r, does answer to its dialog once it may be granted, and
// returns the decision.
func (hs *harness) decide(t *testing.T, r dialogqueueipc.Request, answer func(c app.LayerConfig)) dialogqueueipc.Decision {
	t.Helper()
	got := make(chan dialogqueueipc.Decision, 1)
	go func() { got <- hs.h.Decide(t.Context(), toolAsker, r) }()
	c := hs.open(t)
	hs.advance(consentArming)
	hs.do(func() { answer(c) })
	return <-got
}

func TestAToolOutsideAChatIsAllowedOnceOrDenied(t *testing.T) {
	hs := newHarness(t, nil)
	allow, deny := shelllocale.T("portal-allow"), shelllocale.T("portal-deny")
	request := dialogqueueipc.Request{Body: mailBody, Tool: "mail.send"}
	for _, tc := range []struct {
		name  string
		click string
		want  dialogqueueipc.Decision
	}{
		{"allowed", allow, dialogqueueipc.AllowOnce},
		{"denied", deny, dialogqueueipc.Deny},
	} {
		got := hs.decide(t, request, func(c app.LayerConfig) {
			labels := treetest.Labels(c.Root)
			for _, want := range []string{shelllocale.T("portal-tool-title", i18n.Str("tool", "mail.send")), mailBody, "App claude-code", allow, deny} {
				if !slices.Contains(labels, want) {
					t.Errorf("%s: the dialog says %q, not %q", tc.name, labels, want)
				}
			}
			if drops := treetest.All[*widget.Dropdown](c.Root); len(drops) != 0 {
				t.Errorf("%s: a question of no chat offers %d choices", tc.name, len(drops))
			}
			treetest.Button(t, c.Root, tc.click).OnClick()
		})
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAToolInAChatIsAllowedOnceForTheChatOrDenied(t *testing.T) {
	hs := newHarness(t, nil)
	request := dialogqueueipc.Request{
		Body: mailBody,
		Tool: "mail.send", ChatID: "chat-1",
	}
	allow, deny := shelllocale.T("portal-allow"), shelllocale.T("portal-deny")
	const once, chat = 0, 1
	for _, tc := range []struct {
		name  string
		pick  int
		click string
		want  dialogqueueipc.Decision
	}{
		{"once", once, allow, dialogqueueipc.AllowOnce},
		{"for the chat", chat, allow, dialogqueueipc.AllowChat},
		{"denied", once, deny, dialogqueueipc.Deny},
		{"denied after the chat was picked", chat, deny, dialogqueueipc.Deny},
	} {
		got := hs.decide(t, request, func(c app.LayerConfig) {
			drops := treetest.All[*widget.Dropdown](c.Root)
			if len(drops) != 1 || drops[0].Selected() != once || !slices.Equal(drops[0].Items(), []string{shelllocale.T("portal-allow-once"), shelllocale.T("portal-allow-chat")}) {
				t.Fatalf("%s: %d choices, want one that starts at once", tc.name, len(drops))
			}
			drops[0].SetSelected(tc.pick)
			treetest.Button(t, c.Root, tc.click).OnClick()
		})
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestADialogOfAnUnknownAppSaysSo(t *testing.T) {
	hs := newHarness(t, nil)
	got := make(chan bool, 1)
	go func() {
		ok, _ := hs.h.Access(portaldialogs.Caller{Handle: "/r/unknown"}, portaldialogs.AccessRequest{Title: "Camera"})
		got <- ok
	}()
	c := hs.open(t)
	if labels := treetest.Labels(c.Root); !slices.Contains(labels, shelllocale.T("portal-unnamed-app")) {
		t.Errorf("the dialog says %q, not that it cannot tell the app", labels)
	}
	hs.do(func() { c.OnKey(nil, treetest.Code(xkb.KeyEscape), 0) })
	if <-got {
		t.Error("a dismissed dialog allows")
	}
}

func TestADismissedQuestionIsDenied(t *testing.T) {
	hs := newHarness(t, nil)
	for _, chat := range []string{"", "chat-1"} {
		got := hs.decide(t, dialogqueueipc.Request{Tool: "mail.send", ChatID: chat}, func(c app.LayerConfig) {
			c.OnKey(nil, treetest.Code(xkb.KeyEscape), 0)
		})
		if got != dialogqueueipc.Deny {
			t.Errorf("in chat %q: %q, want it denied", chat, got)
		}
	}
}

func TestAQuestionTakenBackLeavesTheScreenToTheNext(t *testing.T) {
	hs := newHarness(t, nil)
	ask := func(ctx context.Context, handle, tool string) <-chan dialogqueueipc.Decision {
		got := make(chan dialogqueueipc.Decision, 1)
		go func() {
			got <- hs.h.Decide(ctx, portaldialogs.Caller{Handle: handle}, dialogqueueipc.Request{Tool: tool})
		}()
		return got
	}
	ctx, takeBack := context.WithCancel(t.Context())
	first := ask(ctx, ":1.7/a", "first.tool")
	hs.open(t)
	const secondTool = "second.tool"
	second := ask(t.Context(), ":1.7/b", secondTool)
	takeBack()
	if got := <-first; got != dialogqueueipc.Deny {
		t.Errorf("a question taken back = %q, want it denied", got)
	}
	c := hs.open(t)
	if labels := treetest.Labels(c.Root); !slices.Contains(labels, shelllocale.T("portal-tool-title", i18n.Str("tool", secondTool))) {
		t.Errorf("the dialog after it says %q, want the second question", labels)
	}
	if got := <-ask(ctx, ":1.7/c", "third.tool"); got != dialogqueueipc.Deny {
		t.Errorf("a question taken back before it shows = %q, want it denied", got)
	}
	hs.advance(consentArming)
	hs.do(func() { treetest.Button(t, c.Root, "Allow").OnClick() })
	if got := <-second; got != dialogqueueipc.AllowOnce {
		t.Errorf("the second question = %q, want its own answer", got)
	}
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if len(hs.windows) != 2 || !hs.windows[0].closed || !hs.windows[1].closed {
		t.Errorf("%d dialogs were mapped, want two, both closed", len(hs.windows))
	}
}
