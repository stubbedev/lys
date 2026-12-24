package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// script writes an executable script named name holding header lines
// and body into dir, and returns its path.
func script(t *testing.T, dir, name, body string, header ...string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, h := range header {
		b.WriteString("# @lys." + h + "\n")
	}
	b.WriteString(body)
	path := filepath.Join(dir, name)
	fdtest.WriteExecutable(t, path, []byte(b.String()))
	return path
}

// passed waits nothing: every debounce and schedule has passed at once.
func passed(ctx context.Context, _ time.Duration) bool { return ctx.Err() == nil }

// loadLevel is what l's first provider loads.
func loadLevel(t *testing.T, l *Level) []Entry {
	t.Helper()
	var rows []Entry
	l.Providers[0].(Loader).Load(context.Background(), func(e []Entry) { rows = e })
	return rows
}

// formSubtitles are the subtitles of a form's argument rows, in order.
func formSubtitles(t *testing.T, l *Level) []string {
	t.Helper()
	var out []string
	for _, e := range loadLevel(t, l) {
		if _, ok := e.Data.(formField); ok {
			out = append(out, e.Subtitle)
		}
	}
	return out
}

func TestParseScriptReadsModesOutputsAndTypedArguments(t *testing.T) {
	src := `#!/bin/sh
# @lys.title Deploy
# @lys.output detail
# @lys.argument target dropdown
# @lys.option target staging
# @lys.option target production eu
# @lys.argument token password
# @lys.argument when date optional
# @lys.argument notes file optional
# @lys.argument dry checkbox
`
	s, ok, err := ParseScript("/x", strings.NewReader(src))
	if err != nil || !ok {
		t.Fatalf("ok %v err %v", ok, err)
	}
	wantKinds := []ScriptArgKind{ArgDropdown, ArgPassword, ArgDate, ArgFile, ArgCheckbox}
	if s.Output != ScriptDetail || len(s.Args) != len(wantKinds) {
		t.Fatalf("parsed %+v", s)
	}
	for i, k := range wantKinds {
		if s.Args[i].Kind != k {
			t.Errorf("argument %s is kind %d, want %d", s.Args[i].Name, s.Args[i].Kind, k)
		}
	}
	if !slices.Equal(s.Args[0].Options, []string{"staging", "production eu"}) || !s.Args[2].Optional || s.Args[1].Optional {
		t.Errorf("parsed %+v", s.Args)
	}
	list, ok, err := ParseScript("/l", strings.NewReader("# @lys.title L\n# @lys.mode list\n"))
	if err != nil || !ok || list.Mode != ScriptList {
		t.Errorf("list: %+v %v %v", list, ok, err)
	}
	inline, ok, err := ParseScript("/i", strings.NewReader("# @lys.title I\n# @lys.mode inline\n# @lys.refresh 10m\n"))
	if err != nil || !ok || inline.Mode != ScriptInline || inline.Refresh != 10*time.Minute {
		t.Errorf("inline: %+v %v %v", inline, ok, err)
	}
}

func TestParseScriptRefusesDirectivesThatDoNotGoTogether(t *testing.T) {
	for _, bad := range []string{
		"# @lys.mode loud\n",
		"# @lys.output shout\n",
		"# @lys.refresh 1s\n",
		"# @lys.refresh soon\n",
		"# @lys.argument a dropdown checkbox\n",
		"# @lys.argument a kind\n",
		"# @lys.argument a\n# @lys.argument a\n",
		"# @lys.option a x\n",
		"# @lys.argument a\n# @lys.option a x\n",
		"# @lys.argument a dropdown\n# @lys.option a\n",
	} {
		_, _, err := ParseScript("/x", strings.NewReader("# @lys.title T\n"+bad))
		if err == nil || !strings.Contains(err.Error(), "/x:") {
			t.Errorf("%q: err = %v, want one naming the line", bad, err)
		}
	}
	for _, bad := range []string{
		"# @lys.argument a dropdown\n",
		"# @lys.refresh 10m\n",
		"# @lys.mode inline\n",
		"# @lys.mode list\n# @lys.output copy\n",
		"# @lys.mode list\n# @lys.argument a\n",
		"# @lys.mode inline\n# @lys.refresh 10m\n# @lys.argument a\n",
	} {
		_, ok, err := ParseScript("/x", strings.NewReader("# @lys.title T\n"+bad))
		if ok || err == nil || !strings.HasPrefix(err.Error(), "/x: ") {
			t.Errorf("%q: ok %v err = %v, want it refused naming the file", bad, ok, err)
		}
	}
}

func TestEveryArgumentKindHasItsField(t *testing.T) {
	if len(argFields) != len(scriptArgKinds) {
		t.Fatalf("%d fields for %d kinds", len(argFields), len(scriptArgKinds))
	}
	for _, k := range scriptArgKinds {
		f := argFields[k.value]
		if f.show == nil || f.edit == nil || f.kindKey == "" || f.icon == "" || !shelllocale.Desktop().Has(f.kindKey) || !shelllocale.Desktop().Has(f.actionKey) {
			t.Errorf("the %s kind has no whole field: %+v", k.word, f)
		}
	}
}

// formOf is the form of the script at path, as Run opens it.
func formOf(t *testing.T, s *Scripts, path string) *Level {
	t.Helper()
	sc, ok, err := readScript(path)
	if err != nil || !ok {
		t.Fatalf("read %s: %v %v", path, ok, err)
	}
	push, ok := s.withValues(context.Background(), sc, nil).(Push)
	if !ok {
		t.Fatal("Run opened no form")
	}
	return push.Level
}

// formAction runs the action of the form's row id.
func formAction(t *testing.T, form *Level, id string) Outcome {
	t.Helper()
	for _, e := range loadLevel(t, form) {
		if e.ID == id {
			return form.Providers[0].Actions(e)[0].Run(context.Background())
		}
	}
	t.Fatalf("the form has no row %s", id)
	return nil
}

func TestAFormTakesEachKindAndRunsTheScriptWithTheValuesAsArgv(t *testing.T) {
	dir := t.TempDir()
	path := script(t, dir, "deploy", `printf '%s|' "$@"`+"\n",
		"title Deploy", "output copy", "argument target dropdown", "option target staging", "option target prod",
		"argument token password", "argument when date", "argument notes file optional", "argument dry checkbox")
	notes := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(notes, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	s := NewScripts(ScriptsDeps{Dir: dir, Home: dir, Now: func() time.Time { return today }})
	form := formOf(t, s, path)
	if got := formSubtitles(t, form); got[4] != shelllocale.T("launcher-tray-off") || got[0] != shelllocale.T("launcher-script-field-required") {
		t.Fatalf("a new form shows %q", got)
	}
	if slices.ContainsFunc(loadLevel(t, form), func(e Entry) bool { return e.ID == "form-run" }) {
		t.Fatal("an incomplete form offered Run")
	}

	pick := formAction(t, form, "form-field:target").(Push).Level
	options := loadLevel(t, pick)
	if len(options) != 2 || options[1].Title != "prod" {
		t.Fatalf("the dropdown lists %q", entryTitles(options))
	}
	if o := pick.Providers[0].Actions(options[1])[0].Run(context.Background()); o != (Return{}) {
		t.Fatalf("choosing an option gave %#v, want the form again", o)
	}

	secret := formAction(t, form, "form-field:token").(Push).Level
	if !secret.Mask || secret.Query != "" {
		t.Errorf("the password field shows %q masked %v", secret.Query, secret.Mask)
	}
	if o := secret.Submit(context.Background(), ""); o == (Return{}) {
		t.Error("an empty required password was taken")
	}
	secret.Submit(context.Background(), "s3cret $(id)")

	date := formAction(t, form, "form-field:when").(Push).Level
	days := loadLevel(t, date)
	if len(days) != formDateDays || days[0].Data != "2026-12-15" {
		t.Fatalf("the date field offers %v", days)
	}
	if _, ok := date.Submit(context.Background(), "tomorrow").(Stay); !ok {
		t.Error("a date that is no YYYY-MM-DD was taken")
	}
	date.Submit(context.Background(), "2027-01-02")

	file := formAction(t, form, "form-field:notes").(Push).Level
	if _, ok := file.Submit(context.Background(), "~/missing.md").(Stay); !ok {
		t.Error("a file that is not there was taken")
	}
	file.Submit(context.Background(), "~/notes.md")

	if o := formAction(t, form, "form-field:dry"); o != (Reload{}) {
		t.Fatalf("toggling the checkbox gave %#v", o)
	}
	if got := formSubtitles(t, form); !slices.Equal(got, []string{"prod", shownMasked(""), "2027-01-02", notes, shelllocale.T("launcher-tray-on")}) {
		t.Fatalf("the filled form shows %q", got)
	}
	o := formAction(t, form, "form-run")
	if c, ok := o.(Copy); !ok || c.Text != "prod|s3cret $(id)|2027-01-02|"+notes+"|true|" {
		t.Errorf("the script ran to %#v, want every value as its own argument", o)
	}
}

func TestAListScriptListsItsRowsForEachQuery(t *testing.T) {
	dir := t.TempDir()
	script(t, dir, "fruit", `printf '{"items":[{"title":"%s apple","subtitle":"%s","arg":"A","preview":{"markdown":"# A"},"actions":[{"type":"copy"},{"title":"Look up","type":"query","arg":"apple pie"}]},{"title":"plain"}]}' "$1" "$LYS_SCRIPT_CALL"`+"\n",
		"title Fruit", "mode list")
	s := &sink{}
	scripts := NewScripts(ScriptsDeps{Dir: dir, After: passed})
	e := start(t, s, nil, scripts)
	e.SetQuery("fru", 1)
	waittest.Until(t, func() bool { return slices.Contains(titles(s.last()), "Fruit") }, "the script's row")
	if got := scripts.Actions(Entry{Data: Script{Mode: ScriptList}})[0].Title; got != shelllocale.T("launcher-action-open") {
		t.Errorf("a list script's first action is %q, want Open", got)
	}
	e.Activate("script:fruit", 0)
	waittest.Until(t, func() bool { return slices.Equal(titles(s.last()), []string{" apple", "plain"}) }, "the rows for no query")
	e.SetQuery("red", 2)
	waittest.Until(t, func() bool { return slices.Equal(titles(s.last()), []string{"red apple", "plain"}) }, "the rows for the query")
	row := s.last().Rows[0]
	if row.Entry.Subtitle != string(callList) || row.Entry.Preview.File == nil {
		t.Errorf("the row is %+v, want the call in its subtitle and its Markdown in the pane", row.Entry)
	}
	actions := row.Actions()
	if len(actions) != 2 || actions[0].Title != shelllocale.T("launcher-action-copy") || actions[1].Title != "Look up" {
		t.Fatalf("the row's actions are %v", actions)
	}
	if o := actions[0].Run(context.Background()); o != (Copy{Text: "A"}) {
		t.Errorf("Copy gave %#v, want the row's argument", o)
	}
	if o := actions[1].Run(context.Background()); o != (SetQuery{Text: "apple pie"}) {
		t.Errorf("query gave %#v", o)
	}
	if o := s.last().Rows[1].Actions()[0].Run(context.Background()); o != (Copy{Text: "plain"}) {
		t.Errorf("a row without actions or argument gave %#v, want its title copied", o)
	}
	e.SetQuery("", 3)
	waittest.Until(t, func() bool { return slices.Equal(titles(s.last()), []string{" apple", "plain"}) }, "the rows for the emptied field")
}

func TestAListScriptThatPrintsNoValidRowsShowsWhyWithItsStderr(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"junk":   "echo 'not json'; echo 'traceback here' >&2\n",
		"failed": "echo 'no network' >&2; exit 3\n",
	} {
		path := script(t, dir, name, body, "title "+name, "mode list")
		f := &scriptFilter{s: NewScripts(ScriptsDeps{Dir: dir, After: passed}), sc: Script{Path: path, Title: name, Mode: ScriptList}}
		var rows []Entry
		f.Query(context.Background(), "x", func(e []Entry) { rows = e })
		if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-script-failed", i18n.Str("script", name)) {
			t.Fatalf("%s: rows %q, want the failure", name, entryTitles(rows))
		}
		want := map[string]string{"junk": "traceback here", "failed": "no network"}[name]
		if !strings.Contains(rows[0].Preview.Text, want) {
			t.Errorf("%s: the pane says %q, want the stderr %q", name, rows[0].Preview.Text, want)
		}
		summary := map[string]string{
			"junk":   shelllocale.T("launcher-script-failed-rows"),
			"failed": shelllocale.T("launcher-script-failed-status", i18n.Int("status", 3)),
		}[name]
		if rows[0].Subtitle != summary || !strings.HasPrefix(rows[0].Preview.Text, summary) {
			t.Errorf("%s: the row says %q over %q, want the summary %q", name, rows[0].Subtitle, rows[0].Preview.Text, summary)
		}
		if strings.Contains(rows[0].Preview.Text, "exit status") || strings.Contains(rows[0].Preview.Text, "invalid character") {
			t.Errorf("%s: the pane shows the error's own text: %q", name, rows[0].Preview.Text)
		}
		if o := f.Actions(rows[0])[0].Run(context.Background()); o != (Copy{Text: rows[0].Preview.Text}) {
			t.Errorf("%s: Copy Error gave %#v", name, o)
		}
	}
}

func TestScriptRowsAreRefusedWholeForAnyRowTheyCannotTake(t *testing.T) {
	sc := Script{Title: "T"}
	for _, bad := range []string{
		``,
		`[]`,
		`{"items":[{"title":"a","colour":"red"}]}`,
		`{"items":[{"subtitle":"no title"}]}`,
		`{"items":[{"title":"two\nlines"}]}`,
		`{"items":[{"title":"a","icon":"icons/a.png"}]}`,
		`{"items":[{"title":"a","preview":{}}]}`,
		`{"items":[{"title":"a","preview":{"text":"t","markdown":"m"}}]}`,
		`{"items":[{"title":"a","preview":{"image":"a.png"}}]}`,
		`{"items":[{"title":"a","actions":[{"type":"delete"}]}]}`,
		`{"items":[{"title":"a","actions":[{"type":"open","arg":"relative/path"}]}]}`,
		`{"items":[{"title":"` + strings.Repeat("x", scriptLineMaxBytes+1) + `"}]}`,
		`{"items":[]} {"items":[]}`,
		`{"items":[` + strings.TrimSuffix(strings.Repeat(`{"title":"a"},`, scriptRowsMax+1), ",") + `]}`,
	} {
		if rows, err := parseScriptRows(sc, []byte(bad)); err == nil {
			t.Errorf("%.60q was taken as %d rows", bad, len(rows))
		}
	}
	rows, err := parseScriptRows(sc, []byte(`{"items":[{"title":"a","icon":"/i.png","preview":{"image":"/p.png"},"actions":[{"type":"open","arg":"https://x/"},{"type":"paste","arg":"p"}]}]}`))
	if err != nil || len(rows) != 1 || rows[0].Icon != launcher.IconFile("/i.png") || rows[0].Preview.Path != "/p.png" {
		t.Fatalf("rows %+v err %v", rows, err)
	}
}

func TestARowsOpenAndRunActionsActAndSayWhenTheirTargetIsGone(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ran")
	path := script(t, dir, "act", `printf '%s %s' "$LYS_SCRIPT_CALL" "$1" > "`+out+`"`+"\n", "title Act", "mode list")
	var opened []string
	f := &scriptFilter{s: NewScripts(ScriptsDeps{Dir: dir, Env: Env{Open: func(target string) error { opened = append(opened, target); return nil }}}), sc: Script{Path: path, Title: "Act"}}
	rows, err := parseScriptRows(f.sc, []byte(`{"items":[{"title":"a","actions":[{"type":"run","arg":"; rm -rf ~"},{"type":"open","arg":"https://example.org/"},{"type":"open","arg":"`+filepath.Join(dir, "gone")+`"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	actions := f.Actions(rows[0])
	if o := actions[0].Run(context.Background()); o != (Close{}) {
		t.Fatalf("run gave %#v", o)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "action ; rm -rf ~" {
		t.Errorf("the script ran with %q (%v), want the action call and its argument as data", got, err)
	}
	if o := actions[1].Run(context.Background()); o != (Close{}) || !slices.Equal(opened, []string{"https://example.org/"}) {
		t.Errorf("open gave %#v, opened %q", o, opened)
	}
	if o, ok := actions[2].Run(context.Background()).(Failed); !ok || !strings.Contains(o.Summary, "gone") {
		t.Errorf("opening a path gone gave %#v, want it said", o)
	}
}

func TestAListScriptsRunIsEndedWhenTheQueryChanges(t *testing.T) {
	dir := t.TempDir()
	pids := filepath.Join(dir, "pids")
	path := script(t, dir, "slow", `echo $$ >> "`+pids+`"; sleep 300`+"\n", "title Slow", "mode list")
	f := &scriptFilter{s: NewScripts(ScriptsDeps{Dir: dir, After: passed}), sc: Script{Path: path, Title: "Slow"}}
	ctx, cancel := context.WithCancel(context.Background())
	published := make(chan []Entry, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.Query(ctx, "a", func(e []Entry) { published <- e })
	}()
	var pid int
	waittest.Until(t, func() bool {
		data, _ := os.ReadFile(pids)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		return pid > 0
	}, "the script to start")
	cancel()
	waittest.For(t, done, "the run to end")
	waittest.Until(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }, "the script to be gone")
	select {
	case rows := <-published:
		t.Errorf("an overtaken run published %q", entryTitles(rows))
	default:
	}
}

func TestAListScriptWaitsForTheQueryToRest(t *testing.T) {
	dir := t.TempDir()
	path := script(t, dir, "rows", `echo '{"items":[{"title":"row"}]}'`+"\n", "title Rows", "mode list")
	var waited []time.Duration
	var mu sync.Mutex
	after := func(ctx context.Context, d time.Duration) bool {
		mu.Lock()
		waited = append(waited, d)
		mu.Unlock()
		return false
	}
	f := &scriptFilter{s: NewScripts(ScriptsDeps{Dir: dir, After: after}), sc: Script{Path: path, Title: "Rows"}}
	ran := false
	f.Query(context.Background(), "ty", func([]Entry) { ran = true })
	if ran || !slices.Equal(waited, []time.Duration{scriptFilterSettle}) {
		t.Errorf("a query overtaken while resting ran %v, waited %v", ran, waited)
	}
	f.Query(context.Background(), "", func([]Entry) { ran = true })
	if !ran || len(waited) != 1 {
		t.Errorf("the empty query ran %v after waiting %v, want at once", ran, waited)
	}
}

func TestADetailScriptShowsItsOutputAsMarkdown(t *testing.T) {
	dir := t.TempDir()
	path := script(t, dir, "report", "printf '# Status\\nAll **good**\\n'\n", "title Report", "output detail")
	s := NewScripts(ScriptsDeps{Dir: dir})
	push, ok := s.run(context.Background(), Script{Path: path, Title: "Report", Output: ScriptDetail}, nil).(Push)
	if !ok {
		t.Fatal("a detail script showed no level")
	}
	rows := loadLevel(t, push.Level)
	if len(rows) != 1 || rows[0].Title != "Status" {
		t.Fatalf("rows %q", entryTitles(rows))
	}
	file, release, err := rows[0].Preview.File(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "# Status\nAll **good**\n" || filepath.Ext(file) != ".md" {
		t.Errorf("the pane's file %s holds %q (%v)", file, got, err)
	}
	release()
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the pane's file outlived its row: %v", err)
	}
	if o := push.Level.Providers[0].Actions(rows[0])[0].Run(context.Background()); o != (Copy{Text: "# Status\nAll **good**\n"}) {
		t.Errorf("Copy Output gave %#v", o)
	}
	if _, ok := s.run(context.Background(), Script{Path: filepath.Join(dir, "gone"), Title: "Gone", Output: ScriptDetail}, nil).(Failed); !ok {
		t.Error("a script removed since it was listed ran without saying so")
	}
}

// schedule is an After a test steps: each wait is sent on asked and
// passes once the test sends on pass.
type schedule struct {
	asked chan time.Duration
	pass  chan bool
}

func newSchedule() *schedule {
	return &schedule{asked: make(chan time.Duration), pass: make(chan bool)}
}

func (s *schedule) after(ctx context.Context, d time.Duration) bool {
	select {
	case s.asked <- d:
	case <-ctx.Done():
		return false
	}
	select {
	case ok := <-s.pass:
		return ok
	case <-ctx.Done():
		return false
	}
}

func TestAnInlineScriptsLineIsItsSubtitleRunOnlyWhenDue(t *testing.T) {
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script(t, dir, "price", `echo x >> "`+count+`"; printf 'BTC %s\nignored\n' "$LYS_SCRIPT_CALL"`+"\n", "title Price", "mode inline", "refresh 10m")
	script(t, dir, "cmd", "", "title Command")
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	runs := func() int { data, _ := os.ReadFile(count); return strings.Count(string(data), "x") }
	sched := newSchedule()
	lines := NewScriptLines()
	scripts := NewScripts(ScriptsDeps{Dir: dir, After: sched.after, Now: clock})
	var cmds []Entry
	scripts.Load(context.Background(), func(e []Entry) { cmds = e })
	if !slices.Equal(entryTitles(cmds), []string{"Command"}) {
		t.Fatalf("the commands list %q, want the inline script left to its own rows", entryTitles(cmds))
	}
	inline := NewInlineScripts(scripts, lines)
	ctx, cancel := context.WithCancel(context.Background())
	published := make(chan []Entry, 8)
	done := make(chan struct{})
	go func() { defer close(done); inline.Load(ctx, func(e []Entry) { published <- e }) }()
	waittest.For(t, published, "the rows before the run")
	if rows := waittest.For(t, published, "the rows after the run"); rows[0].Subtitle != "BTC inline" {
		t.Fatalf("the row's subtitle is %q, want the script's first line", rows[0].Subtitle)
	}
	if d := waittest.For(t, sched.asked, "the wait for the next run"); d != 10*time.Minute {
		t.Errorf("the next run waits %s, want the refresh", d)
	}
	cancel()
	waittest.For(t, done, "the load to end")

	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { defer close(done); inline.Load(ctx, func(e []Entry) { published <- e }) }()
	if rows := waittest.For(t, published, "the kept line"); rows[0].Subtitle != "BTC inline" {
		t.Errorf("the panel opened again shows %q, want the kept line", rows[0].Subtitle)
	}
	waittest.For(t, sched.asked, "the wait while the line is fresh")
	if runs() != 1 {
		t.Errorf("the script ran %d times, want once while its line is fresh", runs())
	}
	mu.Lock()
	now = now.Add(10 * time.Minute)
	mu.Unlock()
	sched.pass <- true
	waittest.For(t, published, "the rows before the refresh")
	waittest.For(t, published, "the rows after the refresh")
	if runs() != 2 {
		t.Errorf("the script ran %d times, want again once due", runs())
	}
	cancel()
	waittest.For(t, done, "the load to end")
}

func TestAFailingInlineScriptSaysSoAndRefreshRunsItAgain(t *testing.T) {
	dir := t.TempDir()
	path := script(t, dir, "down", "exit 1\n", "title Down", "mode inline", "refresh 1m")
	inline := NewInlineScripts(NewScripts(ScriptsDeps{Dir: dir, After: passed, Now: time.Now}), NewScriptLines())
	sc, _, _ := readScript(path)
	inline.refresh(context.Background(), sc)
	rows := inline.rows([]Script{sc})
	if rows[0].Subtitle != shelllocale.T("launcher-script-inline-failed") {
		t.Errorf("a failing script's row says %q", rows[0].Subtitle)
	}
	actions := inline.Actions(rows[0])
	if actions[0].Title != shelllocale.T("launcher-action-refresh") || slices.ContainsFunc(actions, func(a Action) bool { return a.Title == shelllocale.T("launcher-action-copy-output") }) {
		t.Errorf("a failed line's actions are %v", actions)
	}
	if o := actions[0].Run(context.Background()); o != (Reload{}) {
		t.Errorf("Refresh gave %#v", o)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := actions[0].Run(context.Background()).(Failed); !ok {
		t.Error("refreshing a script removed since it was listed did not say so")
	}
}

func TestTabFillsTheFirstArgumentAndLeavesRunToEnter(t *testing.T) {
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	path := script(t, dir, "greet", `printf '%s' "$1" > "`+ran+`"; printf '%s' "$1"`+"\n", "title Greet", "output copy", "argument name")
	sc, _, _ := readScript(path)
	s := NewScripts(ScriptsDeps{Dir: dir})
	push, ok := s.PassQuery(context.Background(), scriptEntry(sc, ""), "Ada").(Push)
	if !ok {
		t.Fatal("Tab opened no form")
	}
	if _, err := os.Stat(ran); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Tab ran the script (%v)", err)
	}
	rows := loadLevel(t, push.Level)
	if rows[0].ID != "form-run" || rows[1].Subtitle != "Ada" {
		t.Fatalf("the form is %q, want Run first and the query as the argument", entryTitles(rows))
	}
	if o := push.Level.Providers[0].Actions(rows[0])[0].Run(context.Background()); o != (Copy{Text: "Ada"}) {
		t.Errorf("Run gave %#v", o)
	}
}
