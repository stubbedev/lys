package settings

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/sounds"
	"github.com/stubbedev/lys/ui/gtksettings"
	"github.com/stubbedev/lys/ui/widget"
)

func soundNameRow(r *rowSpec) { alertSoundRow("")(r) }

func reminderSoundRow(r *rowSpec) { alertSoundRow("settings-calendar-sound-as-others")(r) }

// alertSoundRow chooses a sound of the theme, after none of its own where
// unset is the message that says what that means.
func alertSoundRow(unset string) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newAlertSoundList(k, slotOf[string](s), k.lists[listSoundNames], unset)
		}
	}
}

func themeAlertSound(env xdg.Env) func(name string) (string, error) {
	return func(name string) (string, error) {
		gtk, err := gtksettings.Load(env)
		if err != nil {
			return "", fmt.Errorf("read the sound theme setting: %w", err)
		}
		return sounds.NewTheme(gtk.SoundThemeName, env.DataSearchPath()).Lookup(name)
	}
}

type alertSound struct {
	name  string
	radio *widget.CheckButton
	play  *widget.Button
}

type alertSoundList struct {
	onBox
	k    *kit
	slot slot[string]
	list lister
	// unset is the message of the choice of no sound, "" for no such choice.
	unset   string
	rows    *widget.ItemGroup
	sounds  []alertSound
	state   *cardState
	problem *inlineState
	syncing bool
}

func newAlertSoundList(k *kit, s slot[string], list lister, unset string) *alertSoundList {
	e := &alertSoundList{k: k, slot: s, list: list, unset: unset}
	e.root = rootBox{widget.NewBox(widget.Column, widget.Current().Spacing/2, 0), owned{e}}
	e.root.AddClass("alert-sound-list")
	e.rows = widget.NewItemGroup()
	e.state = k.cardState()
	scroll := widget.NewScroll(e.rows)
	scroll.VerticalOnly = true
	scroll.SetMaxContentHeight(choiceListPx)
	e.problem = k.inlineState()
	e.root.Append(scroll, false)
	e.root.Append(e.problem.widget(), false)
	e.build(e.names(s.shown()))
	e.refresh()
	return e
}

func alertSoundNames(listed []choice, current string) []string {
	names := make([]string, 0, len(listed)+1)
	for _, c := range listed {
		names = append(names, c.value)
	}
	if current != "" && !slices.Contains(names, current) {
		names = append([]string{current}, names...)
	}
	return names
}

func (e *alertSoundList) names(current string) []string {
	names := alertSoundNames(e.list(), current)
	if e.unset != "" {
		return append([]string{""}, names...)
	}
	return names
}

func (e *alertSoundList) label(name string) string {
	if name == "" {
		return locale.T().Get(e.unset)
	}
	return soundLabel(name)
}

// soundNameMessage starts the messages that name the sounds of the freedesktop
// sound theme, each ending in the name the theme has for it.
const soundNameMessage = "settings-sound-name-"

// soundLabel is what a sound is called: a sound of the freedesktop theme by its
// message, another by its theme's name as words, its dashes and underscores
// spaces, its first letter upper case.
func soundLabel(name string) string {
	if t := locale.T(); t.Has(soundNameMessage + name) {
		return t.Get(soundNameMessage + name)
	}
	words := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' {
			return ' '
		}
		return r
	}, name)
	first, size := utf8.DecodeRuneInString(words)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + words[size:]
}

func (e *alertSoundList) refresh() {
	current := e.slot.shown()
	names := e.names(current)
	if !slices.EqualFunc(names, e.sounds, func(n string, s alertSound) bool { return n == s.name }) {
		e.build(names)
	}
	e.syncing = true
	defer func() { e.syncing = false }()
	for _, s := range e.sounds {
		s.radio.SetChecked(s.name == current)
	}
}

func (e *alertSoundList) build(names []string) {
	e.rows.Clear()
	e.rows.Append(e.state.widget())
	e.sounds = e.sounds[:0]
	for _, name := range names {
		label := e.label(name)
		radio := widget.NewCheckButton(false)
		radio.SetAccessibleName(label)
		if len(e.sounds) > 0 {
			radio.SetGroup(e.sounds[0].radio)
		}
		radio.OnChanged = func(on bool) {
			if on && !e.syncing {
				e.choose(name)
			}
		}
		row := e.k.row(label, "")
		var play *widget.Button
		if name != "" {
			play = e.k.iconButton(symbolic.Play, "settings-sound-alert-play", func() { e.preview(name) })
			play.SetAccessibleName(locale.T().Get("settings-sound-alert-play") + ": " + label)
			row.withControl(play)
		}
		e.rows.Append(row.chosenBy(radio))
		e.sounds = append(e.sounds, alertSound{name: name, radio: radio, play: play})
	}
	if len(e.sounds) == 0 {
		e.state.Empty(symbolic.AudioLines, locale.T().Get("settings-sound-alert-none"))
		return
	}
	e.state.Clear()
}

func (e *alertSoundList) choose(name string) {
	err := e.slot.set(name)
	e.problem.Result(locale.T().Get("settings-sound-alert-not-set"), err)
	if err != nil {
		e.refresh()
	}
}

func (e *alertSoundList) preview(name string) {
	volume := e.k.store.svc.Config().Notification.SoundPolicy().Volume
	async(e.k, func() error { return playAlertSound(e.k, name, volume) }, func(err error) {
		if err != nil {
			log.Printf("settings: play the alert sound %q: %v", name, err)
		}
		e.problem.Result(locale.T().Get("settings-sound-alert-play-failed"), err)
	})
}

func playAlertSound(k *kit, name string, volume float64) error {
	path, err := k.alertSound(name)
	if err != nil {
		return fmt.Errorf("find the sound %q: %w", name, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), soundTimeout)
	defer cancel()
	svc, err := k.sound(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", locale.T().Get("settings-sound-unreachable"), err)
	}
	defer func() { _ = svc.Close() }()
	play := native.SamplePlay{
		Name:   "lys-settings:alert:" + path,
		Volume: native.LinearVolume(volume),
		Props:  native.PropList{"media.role": "event", "event.id": name, "media.name": name, "application.name": settingspage.Program},
	}
	return svc.PlaySample(ctx, play, func() (native.Sample, error) { return sounds.Decode(path) })
}
