package media

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

// Lyrics is the words of a track.
type Lyrics struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	// Text is the words, line by line.
	Text string `json:"text"`
}

func (l Lyrics) view() op.Document { return op.Document{op.Prose(l.Text)} }

func words(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, chosen, Lyrics]{
		Verb: "lyrics", Effect: op.Read, Public: true,
		Summary: locale.Key("media-lyrics"),
		Help:    locale.Key("media-lyrics-help"),
		Params:  func(p *chosen) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, m media, p chosen) (Lyrics, error) {
			player, err := p.player(ctx, m)
			if err != nil {
				return Lyrics{}, err
			}
			found, err := m.Lyrics(ctx, lyrics.Track{Artist: player.Artist, Title: player.Title, Album: player.Album, Length: player.Length})
			if err != nil {
				return Lyrics{}, err
			}
			if !found.Found() {
				return Lyrics{}, locale.Fail("media-error-no-lyrics", locale.Str("title", strconv.Quote(player.Title)), locale.Str("artist", strconv.Quote(player.Artist)))
			}
			lines := make([]string, len(found.Lines))
			for i, line := range found.Lines {
				lines[i] = line.Text
			}
			return Lyrics{Title: player.Title, Artist: player.Artist, Text: strings.Join(lines, "\n")}, nil
		},
		View: Lyrics.view,
	})
}
