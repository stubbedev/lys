package search

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// The values a checkbox argument passes.
const (
	checkboxOn  = "true"
	checkboxOff = "false"
)

// formDateDays is how many days from today a date field offers.
const formDateDays = 7

// scriptForm is a script's arguments as its form holds them: one value
// per argument, in order, each passed as an argv element as it is.
type scriptForm struct {
	s      *Scripts
	sc     Script
	values []string
}

// newScriptForm holds sc's arguments, the first of them given; a
// checkbox not given is off.
func newScriptForm(s *Scripts, sc Script, given []string) *scriptForm {
	values := make([]string, len(sc.Args))
	copy(values, given)
	for i, a := range sc.Args {
		if a.Kind == ArgCheckbox && i >= len(given) {
			values[i] = checkboxOff
		}
	}
	return &scriptForm{s: s, sc: sc, values: values}
}

// missing is the first argument that must have a value and has none.
func (f *scriptForm) missing() (ScriptArg, bool) {
	for i, a := range f.sc.Args {
		if !a.Optional && f.values[i] == "" {
			return a, true
		}
	}
	return ScriptArg{}, false
}

// complete reports whether every argument that must have a value has
// one.
func (f *scriptForm) complete() bool {
	_, missing := f.missing()
	return !missing
}

// level is the form: Run once it is complete, then a row per argument
// with its value, each opening the field its kind takes.
func (f *scriptForm) level() *Level {
	return &Level{Title: f.sc.Title, Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&formRows{f: f}}}
}

// formRows are a form's rows, read again each time a field returns.
type formRows struct{ f *scriptForm }

// The rows' data.
type (
	formRun   struct{}
	formField struct{ index int }
)

func (*formRows) Spec() Spec { return Spec{Section: SectionNone} }

func (*formRows) Immediate() {}

func (r *formRows) Load(_ context.Context, publish func([]Entry)) {
	f := r.f
	entries := make([]Entry, 0, len(f.sc.Args)+1)
	if f.complete() {
		entries = append(entries, Entry{
			ID: "form-run", Title: shelllocale.T("launcher-action-run"), Subtitle: f.sc.Title, Icon: launcher.IconName(symbolic.Play), Data: formRun{},
		})
	}
	for i, a := range f.sc.Args {
		field := argFields[a.Kind]
		subtitle := shelllocale.T("launcher-script-field-required")
		switch {
		case f.values[i] != "":
			subtitle = field.show(f.values[i])
		case a.Optional:
			subtitle = shelllocale.T("launcher-script-field-optional")
		}
		entries = append(entries, Entry{
			ID: "form-field:" + a.Name, Title: a.Name, Subtitle: subtitle, Hint: shelllocale.T(field.kindKey),
			Icon: launcher.IconName(field.icon), Data: formField{index: i},
		})
	}
	publish(entries)
}

func (r *formRows) Actions(e Entry) []Action {
	f := r.f
	switch d := e.Data.(type) {
	case formRun:
		return []Action{{Title: shelllocale.T("launcher-action-run"), Icon: symbolic.Play, Run: func(ctx context.Context) Outcome {
			if a, missing := f.missing(); missing {
				return Stay{Message: shelllocale.T("launcher-script-argument-required", i18n.Str("name", a.Name))}
			}
			return f.s.run(ctx, f.sc, f.values)
		}}}
	case formField:
		field := argFields[f.sc.Args[d.index].Kind]
		return []Action{{Title: shelllocale.T(field.actionKey), Icon: field.icon, Run: func(context.Context) Outcome {
			return field.edit(f, d.index)
		}}}
	}
	return nil
}

// argField is how a kind of argument shows in the form and is edited:
// its value as its row shows it, its kind's name and icon, the action
// editing it and what that does.
type argField struct {
	show      func(value string) string
	kindKey   string
	icon      string
	actionKey string
	edit      func(f *scriptForm, i int) Outcome
}

// argFields hold an argField for every ScriptArgKind.
// editTyped edits argument i as text typed.
func editTyped(f *scriptForm, i int) Outcome {
	return Push{Level: f.typed(i, false, f.values[i], f.set)}
}

var argFields = [...]argField{
	ArgText:      {show: shownAsIs, kindKey: "launcher-script-kind-text", icon: symbolic.Type, actionKey: "launcher-action-edit", edit: editTyped},
	ArgSelection: {show: shownAsIs, kindKey: "launcher-script-kind-selection", icon: symbolic.Type, actionKey: "launcher-action-edit", edit: editTyped},
	ArgPassword: {show: shownMasked, kindKey: "launcher-script-kind-password", icon: symbolic.KeyRound, actionKey: "launcher-action-edit", edit: func(f *scriptForm, i int) Outcome {
		return Push{Level: f.typed(i, true, "", f.set)}
	}},
	ArgDropdown: {show: shownAsIs, kindKey: "launcher-script-kind-dropdown", icon: symbolic.List, actionKey: "launcher-action-choose", edit: func(f *scriptForm, i int) Outcome {
		return Push{Level: f.choices(i, func(context.Context) ([]string, error) { return f.sc.Args[i].Options, nil }, shownAsIs)}
	}},
	ArgFile: {show: shownAsIs, kindKey: "launcher-script-kind-file", icon: symbolic.File, actionKey: "launcher-action-choose", edit: func(f *scriptForm, i int) Outcome {
		return Push{Level: f.typed(i, false, f.values[i], f.setFile)}
	}},
	ArgDate: {show: shownAsIs, kindKey: "launcher-script-kind-date", icon: symbolic.Calendar, actionKey: "launcher-action-choose", edit: func(f *scriptForm, i int) Outcome {
		level := f.choices(i, func(context.Context) ([]string, error) { return nextDays(f.s.d.Now(), formDateDays), nil }, shownAsDay)
		level.Placeholder, level.SubmitTitle = time.DateOnly, shelllocale.T("launcher-action-set")
		level.Submit = func(_ context.Context, text string) Outcome { return f.setDate(i, text) }
		return Push{Level: level}
	}},
	ArgCheckbox: {show: shownChecked, kindKey: "launcher-script-kind-checkbox", icon: symbolic.Check, actionKey: "launcher-action-toggle", edit: func(f *scriptForm, i int) Outcome {
		f.values[i] = checkboxValue(f.values[i] != checkboxOn)
		return Reload{}
	}},
}

func shownAsIs(v string) string { return v }
func shownMasked(string) string { return strings.Repeat("•", 8) }
func shownChecked(v string) string {
	if v == checkboxOn {
		return shelllocale.T("launcher-tray-on")
	}
	return shelllocale.T("launcher-tray-off")
}

// checkboxValue is the value a checkbox passes when on is its state.
func checkboxValue(on bool) string {
	if on {
		return checkboxOn
	}
	return checkboxOff
}

// shownAsDay is a date value as a row names it: its weekday and date.
func shownAsDay(v string) string {
	day, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return v
	}
	return shelllocale.Desktop().Date(day)
}

// nextDays are the dates of from's day and the days after it, n in all.
func nextDays(from time.Time, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = from.AddDate(0, 0, i).Format(time.DateOnly)
	}
	return out
}

// typed is a field typed in for argument i, masked when it is a secret,
// starting as text; Enter hands the text to set.
func (f *scriptForm) typed(i int, mask bool, text string, set func(i int, text string) Outcome) *Level {
	a := f.sc.Args[i]
	return &Level{
		Title: f.sc.Title, Placeholder: a.Name, Mask: mask, Query: text, SubmitTitle: shelllocale.T("launcher-action-set"),
		Submit: func(_ context.Context, text string) Outcome { return set(i, text) },
	}
}

// choices is a field picking argument i's value from what list lists,
// each named by name.
func (f *scriptForm) choices(i int, list func(context.Context) ([]string, error), name func(string) string) *Level {
	a := f.sc.Args[i]
	return &Level{Title: f.sc.Title, Placeholder: a.Name, Providers: []Provider{&targets[string]{
		list: list,
		entry: func(v string) (Entry, bool) {
			e := Entry{ID: "choice:" + v, Title: name(v)}
			if v == f.values[i] {
				e.Subtitle = shelllocale.T("launcher-script-field-current")
			}
			return e, true
		},
		act: func(v string) Action {
			return Action{Title: shelllocale.T("launcher-action-choose"), Icon: symbolic.Check, Run: func(context.Context) Outcome { return f.set(i, v) }}
		},
	}}}
}

// set gives argument i the value text, refusing an empty one it must
// have, and goes back to the form.
func (f *scriptForm) set(i int, text string) Outcome {
	if text == "" && !f.sc.Args[i].Optional {
		return Stay{Message: shelllocale.T("launcher-script-argument-required", i18n.Str("name", f.sc.Args[i].Name))}
	}
	f.values[i] = text
	return Return{}
}

// setFile gives argument i the file typed, `~` for the home directory,
// once it is on the disk.
func (f *scriptForm) setFile(i int, text string) Outcome {
	if text == "" {
		return f.set(i, "")
	}
	path, err := filepath.Abs(xdg.ExpandHome(text, f.s.d.Home))
	if err != nil {
		return Stay{Message: shelllocale.T("launcher-path-gone", i18n.Str("path", text))}
	}
	if _, err := os.Stat(path); err != nil {
		return Stay{Message: shelllocale.T("launcher-path-gone", i18n.Str("path", path))}
	}
	return f.set(i, path)
}

// setDate gives argument i the date typed as YYYY-MM-DD.
func (f *scriptForm) setDate(i int, text string) Outcome {
	if text == "" {
		return f.set(i, "")
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(text))
	if err != nil {
		return Stay{Message: shelllocale.T("launcher-script-date-expected", i18n.Str("format", time.DateOnly))}
	}
	return f.set(i, day.Format(time.DateOnly))
}
