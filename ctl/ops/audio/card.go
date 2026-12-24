package audio

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// Card is a sound card, with the profiles it can be switched to now.
type Card struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Profile     string   `json:"profile"`
	Profiles    []string `json:"profiles"`
}

var cardFields = op.Fields[Card]{
	{Label: "audio-label-card", Value: func(c Card) op.Value { return op.Text(c.Description) }},
	{Label: "ctl-label-profile", Value: func(c Card) op.Value { return op.Text(c.Profile) }},
	{Label: "ctl-label-name", Value: func(c Card) op.Value { return op.Text(c.Name).In(op.Muted) }},
}

func cards(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, op.None, []Card]{
		Verb: "cards", Effect: op.Read, Public: true,
		Summary: locale.Key("audio-cards"),
		Run: func(ctx context.Context, s sound, _ op.None) ([]Card, error) {
			entries, err := s.Cards(ctx)
			if err != nil {
				return nil, err
			}
			listed := make([]Card, len(entries))
			for i, c := range entries {
				listed[i] = Card{Name: c.Name, Description: c.Description, Profile: c.Active, Profiles: c.Profiles}
			}
			return listed, nil
		},
		View: cardFields.Table(locale.Key("audio-cards-empty"), nil),
	})
}

func findCard(ctx context.Context, s sound, name string) (pulse.CardEntry, error) {
	entries, err := s.Cards(ctx)
	if err != nil {
		return pulse.CardEntry{}, err
	}
	return named.One(named.Kind{NoneCalled: "audio-error-no-card", SeveralCalled: "audio-error-several-cards"}, entries, name, func(c pulse.CardEntry, name string) bool {
		return c.Name == name || strings.EqualFold(c.Description, name)
	})
}

// Profile is what a card is set up for, such as stereo or surround.
type Profile struct {
	Card    string `json:"card"`
	Profile string `json:"profile"`
}

func (p Profile) view() op.Document { return op.Answer(op.Text(p.Profile)) }

type profileParams struct {
	Card    string
	Profile *string
}

func profile(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, profileParams, Profile]{
		Verb: "profile", Effect: op.Write, Public: true,
		Summary: locale.Key("audio-profile"),
		Help:    locale.Key("audio-profile-help"),
		Params: func(p *profileParams) []op.Param {
			return []op.Param{
				op.Arg("card", &p.Card, locale.Key("audio-profile-card")).Completing(
					named.Completing(on, func(ctx context.Context, s sound) ([]pulse.CardEntry, error) { return s.Cards(ctx) },
						func(c pulse.CardEntry) op.Candidate {
							return op.Candidate{Value: c.Name, Help: locale.Verbatim(c.Description)}
						})),
				op.OptionalArg("profile", &p.Profile, locale.Key("audio-profile-profile")).Completing(
					named.Completing(on, func(ctx context.Context, s sound) ([]string, error) {
						card, err := findCard(ctx, s, p.Card)
						return card.Profiles, err
					}, func(name string) op.Candidate { return op.Candidate{Value: name} })),
			}
		},
		Run: func(ctx context.Context, s sound, p profileParams) (Profile, error) {
			card, err := findCard(ctx, s, p.Card)
			if err != nil || p.Profile == nil {
				return Profile{Card: card.Name, Profile: card.Active}, err
			}
			return Profile{Card: card.Name, Profile: *p.Profile}, s.SetCardProfile(ctx, card.Index, *p.Profile)
		},
		View: Profile.view,
	})
}
