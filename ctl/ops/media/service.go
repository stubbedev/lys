package media

import (
	"context"
	"iter"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/mpris"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

// media is what the operations need of the media service. A player goes by
// its ID, and "" is the active one.
type media interface {
	Players(context.Context) (mpris.Players, error)
	// Follow is the players now and after each change, until ctx ends.
	Follow(context.Context) iter.Seq2[mpris.Players, error]
	Play(ctx context.Context, player string) error
	Pause(ctx context.Context, player string) error
	PlayPause(ctx context.Context, player string) error
	Stop(ctx context.Context, player string) error
	Next(ctx context.Context, player string) error
	Previous(ctx context.Context, player string) error
	Position(ctx context.Context, player string) (time.Duration, error)
	SetPosition(ctx context.Context, player string, position time.Duration) error
	SetShuffle(ctx context.Context, player string, on bool) error
	ToggleShuffle(ctx context.Context, player string) error
	SetLoop(ctx context.Context, player string, mode mpris.LoopMode) error
	SetActivePlayer(ctx context.Context, player string) error
	// Lyrics finds the lyrics of a track, none when nobody wrote them down.
	Lyrics(context.Context, lyrics.Track) (lyrics.Lyrics, error)
}

func onMedia1(c *dial.Connections) op.Service[media] {
	return dial.Session(c, dial.Identity{Name: locale.Key("media-service"), Provider: identity.Name},
		func(conn *dbus.Conn) media { return service{mpris.NewClient(conn)} })
}

// service is the media service over Media1.
type service struct{ *mpris.Client }

func (s service) Follow(ctx context.Context) iter.Seq2[mpris.Players, error] {
	return latest.Of(ctx, s.Client.Follow)
}

func (service) Lyrics(ctx context.Context, track lyrics.Track) (lyrics.Lyrics, error) {
	found, err := lyrics.Open(xdg.OS)
	if err != nil {
		return lyrics.Lyrics{}, err
	}
	defer found.Close()
	return found.Get(ctx, track)
}
