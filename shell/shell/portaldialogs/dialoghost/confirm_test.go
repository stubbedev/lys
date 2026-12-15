package dialoghost

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/shell/shell/dialogqueue"
)

func TestConfirmShowsFullTextAndAnswers(t *testing.T) {
	hs := newHarness(t, nil)
	body := "To: a@b\nSubject: Hi\n\nHello\n\nAttachment: /tmp/a\n---\n- old\n+ new"
	for _, tc := range []struct {
		click string
		want  bool
	}{{"Allow", true}, {"Deny", false}} {
		got := make(chan bool, 1)
		go func() {
			got <- hs.h.Confirm(dialogqueue.ConfirmRequest{
				Title: "Allow mail.send?", Body: body, GrantLabel: "Allow", DenyLabel: "Deny",
			})
		}()
		c := hs.open(t)
		labels := treetest.Labels(c.Root)
		if !slices.Contains(labels, "Allow mail.send?") || !slices.Contains(labels, body) {
			t.Errorf("labels = %q, want title and full body", labels)
		}
		if !slices.Contains(labels, "An application") {
			t.Errorf("labels = %q, want the requester", labels)
		}
		hs.advance(consentArming)
		hs.do(func() { treetest.Button(t, c.Root, tc.click).OnClick() })
		if r := <-got; r != tc.want {
			t.Errorf("%s answered %v, want %v", tc.click, r, tc.want)
		}
	}
}

func TestConfirmUsesDefaultButtonLabels(t *testing.T) {
	hs := newHarness(t, nil)
	got := make(chan bool, 1)
	go func() {
		got <- hs.h.Confirm(dialogqueue.ConfirmRequest{Title: "Allow power.shutdown?", Body: "Shut down"})
	}()
	c := hs.open(t)
	if labels := treetest.Labels(c.Root); !slices.Contains(labels, "Allow power.shutdown?") || !slices.Contains(labels, "Shut down") {
		t.Errorf("labels = %q", labels)
	}
	hs.advance(consentArming)
	hs.do(func() { treetest.Button(t, c.Root, "Allow").OnClick() })
	if !<-got {
		t.Error("the default allow button did not grant")
	}
}
