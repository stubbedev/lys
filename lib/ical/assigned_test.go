package ical

import (
	"strings"
	"testing"
	"time"
)

func TestATodoSaysWhereItWasAssigned(t *testing.T) {
	for name, tc := range map[string]struct {
		to   Assignment
		line string
	}{
		"in a document":      {Assignment{OriginDocument, "https://docs.example/d/1?a=b;c"}, "X-LYS-ASSIGNED;X-LYS-ORIGIN=document:https://docs.example/d/1?a=b;c"},
		"without an address": {Assignment{From: OriginChat}, "X-LYS-ASSIGNED;X-LYS-ORIGIN=chat:"},
		"nowhere":            {Assignment{}, ""},
	} {
		c, e := undatedTodo(t)
		e.Assigned = tc.to
		edited, err := c.Change(Edit{UID: "u", Now: time.Unix(0, 0)}, e)
		if err != nil {
			t.Fatal(err)
		}
		text := string(edited.Calendar.Encode())
		if strings.Contains(text, "X-LYS") != (tc.line != "") || !strings.Contains(text, tc.line) {
			t.Errorf("%s: it is\n%s", name, text)
		}
		again, err := Read([]byte(text), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.Todos()[0].Assigned; got != tc.to {
			t.Errorf("%s: it reads as %+v", name, got)
		}
		own := string(again.Unassigned().Encode())
		if strings.Contains(own, "X-LYS") || !strings.Contains(own, "X-KEEP:1") {
			t.Errorf("%s: a copy is\n%s", name, own)
		}
	}
}

func TestATodoFromAnOriginNobodyKnowsIsAssigned(t *testing.T) {
	c, err := Read([]byte(strings.Replace(undated, "X-KEEP:1", "X-LYS-ASSIGNED;X-LYS-ORIGIN=board:https://x.example/", 1)), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Todos()[0].Assigned; got != (Assignment{OriginOther, "https://x.example/"}) {
		t.Errorf("it is %+v", got)
	}
}
