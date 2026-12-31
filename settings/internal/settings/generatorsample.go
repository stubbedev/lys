package settings

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const generatorSampleChars = 32

type generatorRules interface {
	Generate(random io.Reader) (string, error)
}

// presetRules reads a generator preset card into the rules lys-shell's
// generator draws from: a key the card leaves unset is the preset's
// default, as the shell reads it.
type presetRules func(field func(key string) valuePlace) (generatorRules, error)

// readSet reads the card's field at key into into, which keeps what it
// holds while the field is unset.
func readSet[T any](field func(key string) valuePlace, key string, into *T) error {
	v, set, err := slotOf[T](field(key)).lookup()
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	if set {
		*into = v
	}
	return nil
}

func passwordRules(field func(key string) valuePlace) (generatorRules, error) {
	p := config.DefaultsBitwardenPasswordPreset()
	err := errors.Join(
		readSet(field, "length", &p.Length),
		readSet(field, "charsets", &p.Charsets),
		readSet(field, "avoid-ambiguous", &p.AvoidAmbiguous),
	)
	if err != nil {
		return nil, err
	}
	return p.Rules(), nil
}

func passphraseRules(field func(key string) valuePlace) (generatorRules, error) {
	p := config.DefaultsBitwardenPassphrasePreset()
	err := errors.Join(
		readSet(field, "words", &p.Words),
		readSet(field, "separator", &p.Separator),
		readSet(field, "capitalize", &p.Capitalize),
		readSet(field, "number", &p.Number),
	)
	if err != nil {
		return nil, err
	}
	return p.Rules(), nil
}

func generatorSampleField(rules presetRules) cardField {
	return cardField{label: "settings-generator-sample", fill: true, item: func(k *kit, field func(string) valuePlace) control {
		return newGeneratorSample(k, field, rules)
	}}
}

// generatorSample is a preset's sample: a secret drawn from its rules
// as they stand, drawn again on demand or when they change, which can
// be copied.
type generatorSample struct {
	onBox
	k       *kit
	field   func(key string) valuePlace
	rules   presetRules
	text    *widget.Label
	again   *widget.Button
	copy    *widget.Button
	problem *inlineState
	sample  string
	// drawn are the rules the sample was drawn from, nil for ones that could
	// not be read.
	drawn generatorRules
}

func newGeneratorSample(k *kit, field func(key string) valuePlace, rules presetRules) *generatorSample {
	g := &generatorSample{k: k, field: field, rules: rules, problem: k.inlineState()}
	g.root = rootBox{gapBox(widget.Column), owned{g}}
	g.root.AddClass("generator-sample")
	g.text = k.label("", "generator-sample-text", css.Monospace)
	g.text.SetEllipsize(widget.EllipsizeMiddle)
	g.text.SetMaxWidthChars(generatorSampleChars)
	g.again = k.reloadButton("settings-generator-sample-again", g.draw)
	g.copy = k.copyButton("settings-generator-sample-copy", g.copySample)
	line := gapBox(widget.Row)
	line.AppendAligned(g.text, true, widget.AlignCenter)
	line.AppendAligned(g.again, false, widget.AlignCenter)
	line.AppendAligned(g.copy, false, widget.AlignCenter)
	g.root.Append(line, false)
	g.root.Append(g.problem.widget(), false)
	g.draw()
	return g
}

func (g *generatorSample) refresh() {
	if rules, err := g.rules(g.field); err != nil || !reflect.DeepEqual(rules, g.drawn) {
		g.draw()
	}
}

func (g *generatorSample) draw() {
	g.sample, g.drawn = "", nil
	rules, err := g.rules(g.field)
	if err == nil {
		g.drawn = rules
		g.sample, err = rules.Generate(rand.Reader)
	}
	g.copy.SetEnabled(err == nil)
	g.text.SetText(g.sample)
	g.text.SetTooltip(g.sample)
	g.problem.Result(locale.T().Get("settings-generator-sample-failed"), err)
}

func (g *generatorSample) copySample() {
	g.problem.Result(locale.T().Get("settings-generator-sample-copy-failed"), g.k.copySecret(g.sample))
}
