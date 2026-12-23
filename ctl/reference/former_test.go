package main

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/formercommand"
)

func TestTheFormerCommandsAreListedByTheirProgram(t *testing.T) {
	page := string(former([]formercommand.Command{
		{Former: "one a", Current: "lysctl audio volume --input"},
		{Former: "two b", Current: "lysctl launcher -dmenu"},
		{Former: "one c", Current: "lysctl wm binds"},
		{Former: "two d", Current: "another"},
	}, []formercommand.Dropped{{Former: "one e", Instead: "Use `f`."}}))
	const want = `
## one

| Before | Now |
| --- | --- |
| ` + "`one a` | [`lysctl audio volume --input`](/ctl/reference/audio#volume) |\n" +
		"| `one c` | [`lysctl wm binds`](/ctl/reference/wm#binds) |" + `

## two

| Before | Now |
| --- | --- |
| ` + "`two b` | [`lysctl launcher -dmenu`](/ctl/reference/launcher) |\n" +
		"| `two d` | `another` |\n" + `
## Without a successor

| Before | Instead |
| --- | --- |
` + "| `one e` | Use `f`. |\n"
	if !strings.Contains(page, want) {
		t.Errorf("the page lacks %q:\n%s", want, page)
	}
}
