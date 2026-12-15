package search

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// FocusGate tells whether a Focus session blocks an app
// (*focus.Service).
type FocusGate interface {
	Blocked(ids ...string) (focus.Session, bool)
}

// FocusSessions runs the Focus sessions (*focus.Service).
type FocusSessions interface {
	FocusGate
	Current() (focus.Session, bool)
	Start(p focus.Profile, ends time.Time) (focus.Session, error)
	End() bool
}

// focusWord starts a query starting a session: `focus 45m deep work`.
const focusWord = "focus "

// iconFocus leads every Focus row.
const iconFocus = config.FocusIcon

// focusPresets are the lengths a profile's Start Focus offers.
var focusPresets = []string{"25m", "45m", "1h", "2h"}

// errFocusOver is End Focus chosen once the session already ended.
var errFocusOver = errors.New("the Focus session already ended")

// focusProfiles are the profiles a session is started with: the
// configured ones, or one blocking nothing for none.
func focusProfiles(configured []focus.Profile) []focus.Profile {
	if len(configured) == 0 {
		return []focus.Profile{{}}
	}
	return configured
}

// focusTitleArgs names p in a row's title.
func focusTitleArgs(p focus.Profile) i18n.Arg { return i18n.Str("profile", p.Title()) }

// startFocus is the action starting a session of p for s.
func startFocus(sessions FocusSessions, now func() time.Time, title string, p focus.Profile, s span) Action {
	return Action{Title: title, Icon: iconFocus, Run: func(context.Context) Outcome {
		if _, err := sessions.Start(p, s.End(now())); err != nil {
			return failed(title, err)
		}
		return Close{}
	}}
}

// FocusAnswer answers `focus 45m`, `focus until 12:00`, and either with
// the start of a profile's name after it, with a Focus session of each
// profile it names, every one for no name. Any other query costs a
// comparison.
type FocusAnswer struct {
	sessions FocusSessions
	profiles []focus.Profile
	now      func() time.Time
}

// NewFocusAnswer starts sessions of profiles through sessions, timed by
// now.
func NewFocusAnswer(sessions FocusSessions, profiles []focus.Profile, now func() time.Time) *FocusAnswer {
	return &FocusAnswer{sessions: sessions, profiles: focusProfiles(profiles), now: now}
}

// Spec implements Provider.
func (*FocusAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*FocusAnswer) prefixes() []string { return []string{"focus"} }

// focusStart is an answer's data: the profile and the span.
type focusStart struct {
	profile focus.Profile
	span    span
}

// Answer implements Answerer.
func (a *FocusAnswer) Answer(query string) []Entry {
	rest, ok := typedArg(query, focusWord)
	if !ok || rest == "" {
		return nil
	}
	s, name, ok := focusSpan(rest)
	if !ok {
		return nil
	}
	var out []Entry
	for _, p := range a.profiles {
		if name != "" && !strings.HasPrefix(strings.ToLower(p.Name), strings.ToLower(name)) {
			continue
		}
		out = append(out, Entry{
			ID: "focus-start:" + p.Name, Title: s.title("launcher-focus-for", "launcher-focus-until", focusTitleArgs(p)),
			Keywords: i18n.T("launcher-focus-keywords"), Icon: launcher.IconName(iconFocus), Data: focusStart{profile: p, span: s},
		})
	}
	return out
}

// focusSpan reads `45m`, `for 45m` or `until 12:00`, then a profile's
// name, if any.
func focusSpan(text string) (span, string, bool) {
	words := strings.Fields(text)
	take := 1
	if len(words) > 0 && (strings.EqualFold(words[0], strings.TrimSpace(spanFor)) || strings.EqualFold(words[0], strings.TrimSpace(spanUntil))) {
		take = 2
	}
	if len(words) < take {
		return span{}, "", false
	}
	s, ok := parseSpan(strings.Join(words[:take], " "))
	return s, strings.Join(words[take:], " "), ok
}

// Actions implements Provider: the session starts when chosen.
func (a *FocusAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(focusStart)
	if !ok {
		return nil
	}
	return []Action{startFocus(a.sessions, a.now, e.Title, d.profile, d.span)}
}

// FocusRows lists End Focus while a session runs, suggested before
// anything is typed, and each profile's Focus otherwise, which asks how
// long, from two typed letters. The session is read as the panel opens.
type FocusRows struct {
	sessions FocusSessions
	profiles []focus.Profile
	now      func() time.Time
}

// NewFocusRows runs sessions of profiles through sessions, timed by now.
func NewFocusRows(sessions FocusSessions, profiles []focus.Profile, now func() time.Time) *FocusRows {
	return &FocusRows{sessions: sessions, profiles: focusProfiles(profiles), now: now}
}

// Spec implements Provider.
func (*FocusRows) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// Immediate implements Immediate: the session is in memory.
func (*FocusRows) Immediate() {}

// The rows' data.
type (
	focusEnd     struct{ session focus.Session }
	focusProfile struct{ profile focus.Profile }
)

// Load implements Loader.
func (r *FocusRows) Load(_ context.Context, publish func([]Entry)) {
	keywords := i18n.T("launcher-focus-keywords")
	if sess, ok := r.sessions.Current(); ok {
		publish([]Entry{{
			ID: "focus-end", Learn: "focus-end", Title: i18n.T("launcher-focus-end"), Subtitle: sess.Summary(r.now()), Keywords: keywords,
			Icon: launcher.IconName(iconFocus), Data: focusEnd{session: sess},
		}})
		return
	}
	out := make([]Entry, len(r.profiles))
	for i, p := range r.profiles {
		id := "focus:" + p.Name
		out[i] = Entry{
			ID: id, Learn: id, Title: i18n.T("launcher-focus-start", focusTitleArgs(p)), Keywords: keywords,
			Icon: launcher.IconName(iconFocus), Data: focusProfile{profile: p},
		}
	}
	publish(out)
}

// Suggests implements Suggester: End Focus.
func (*FocusRows) Suggests(e *Entry) bool {
	_, ok := e.Data.(focusEnd)
	return ok
}

// Actions implements Provider: End Focus, saying so when the session
// ended since it was listed; a profile's Focus asks how long.
func (r *FocusRows) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case focusEnd:
		return []Action{{Title: e.Title, Icon: iconFocus, Run: func(context.Context) Outcome {
			if !r.sessions.End() {
				return Failed{Summary: i18n.T("launcher-focus-over"), Err: errFocusOver}
			}
			return Close{}
		}}}
	case focusProfile:
		return []Action{{Title: e.Title, Icon: iconFocus, Run: func(context.Context) Outcome {
			return Push{Level: r.lengthLevel(d.profile)}
		}}}
	}
	return nil
}

// lengthLevel asks how long a session of p lasts: a preset, or a length
// or `until` a time typed.
func (r *FocusRows) lengthLevel(p focus.Profile) *Level {
	title := i18n.T("launcher-focus-start", focusTitleArgs(p))
	return &Level{
		Title: title, Placeholder: i18n.T("launcher-focus-length-placeholder"), SubmitTitle: i18n.T("launcher-action-start"),
		Providers: []Provider{&targets[string]{
			list: func(context.Context) ([]string, error) { return focusPresets, nil },
			entry: func(length string) (Entry, bool) {
				s, ok := parseSpan(length)
				return Entry{ID: "focus-length:" + length, Title: s.title("launcher-focus-for", "launcher-focus-until", focusTitleArgs(p)), Icon: launcher.IconName(iconFocus)}, ok
			},
			act: func(length string) Action {
				s, _ := parseSpan(length)
				return startFocus(r.sessions, r.now, s.title("launcher-focus-for", "launcher-focus-until", focusTitleArgs(p)), p, s)
			},
		}},
		Submit: func(ctx context.Context, text string) Outcome {
			s, ok := parseSpan(text)
			if !ok {
				return Stay{Message: i18n.T("launcher-focus-length-expected")}
			}
			return startFocus(r.sessions, r.now, title, p, s).Run(ctx)
		},
	}
}

// FocusCheck refuses launching what a Focus session blocks: Gate tells,
// Now reads the time it has left; a nil Gate refuses nothing.
type FocusCheck struct {
	Gate FocusGate
	Now  func() time.Time
}

// refusal is what launching app says while a session blocks it: nil
// while none does.
func (c FocusCheck) refusal(app *desktopentry.App) Outcome {
	if c.Gate == nil {
		return nil
	}
	message, blocked := FocusRefusal(c.Gate, c.Now(), app)
	if !blocked {
		return nil
	}
	return Stay{Message: message}
}

// FocusRefusal is what launching app says at now while gate's session
// blocks it by its app id or its window class; false while none does.
func FocusRefusal(gate FocusGate, now time.Time, app *desktopentry.App) (string, bool) {
	class, _ := app.String("StartupWMClass")
	sess, blocked := gate.Blocked(app.AppID(), class)
	if !blocked {
		return "", false
	}
	return i18n.T("focus-blocked", i18n.Str("app", app.DisplayName()), i18n.Int("minutes", sess.MinutesLeft(now))), true
}
