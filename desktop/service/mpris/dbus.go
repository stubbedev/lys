package mpris

import (
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/shellbus"
)

// Interface is lys-shell's own interface over the media service.
const Interface = "dev.stubbe.lys.Media1"

// Address is where the shell serves the media service.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.MediaPath, Interface: Interface}

// PlayerState is a player as Media1 tells it.
type PlayerState struct {
	// ID is the player's bus name.
	ID           string        `json:"id"`
	Identity     string        `json:"identity"`
	DesktopEntry string        `json:"desktop_entry"`
	State        PlaybackState `json:"state"`
	Title        string        `json:"title"`
	Artist       string        `json:"artist"`
	Album        string        `json:"album"`
	ArtURL       string        `json:"art_url"`
	// Length is 0 when the player tells none. JSON has no unit for it: who
	// writes one adds it under a name that says the unit.
	Length  time.Duration `json:"-"`
	Loop    LoopMode      `json:"loop"`
	Shuffle ShuffleMode   `json:"shuffle"`
	// Volume is in percent.
	Volume        float64 `json:"volume"`
	CanSeek       bool    `json:"can_seek"`
	CanGoNext     bool    `json:"can_go_next"`
	CanGoPrevious bool    `json:"can_go_previous"`
}

// Players are the players there are, and which one is meant when none is
// named.
type Players struct {
	All []PlayerState
	// Active is the id of the active player, "" when there is none.
	Active string
}

// Named is the player with that id, the active one for "".
func (p Players) Named(id string) (PlayerState, error) {
	if id == "" {
		id = p.Active
	}
	if id == "" {
		return PlayerState{}, errNoActivePlayer
	}
	i := slices.IndexFunc(p.All, func(player PlayerState) bool { return player.ID == id })
	if i < 0 {
		return PlayerState{}, noPlayer(id)
	}
	return p.All[i], nil
}

type sentPlayer struct {
	ID, Identity, DesktopEntry, State string
	Title, Artist, Album, ArtURL      string
	LengthMS                          int64
	Loop, Shuffle                     string
	Volume                            float64
	CanSeek, CanGoNext, CanGoPrevious bool
}

func (p PlayerState) sent() sentPlayer {
	return sentPlayer{
		ID: p.ID, Identity: p.Identity, DesktopEntry: p.DesktopEntry, State: p.State.String(),
		Title: p.Title, Artist: p.Artist, Album: p.Album, ArtURL: p.ArtURL, LengthMS: p.Length.Milliseconds(),
		Loop: p.Loop.String(), Shuffle: p.Shuffle.String(), Volume: p.Volume,
		CanSeek: p.CanSeek, CanGoNext: p.CanGoNext, CanGoPrevious: p.CanGoPrevious,
	}
}

func (p sentPlayer) received() (PlayerState, error) {
	state, err := playbackStates.parse(p.State)
	if err != nil {
		return PlayerState{}, fmt.Errorf("the state of the player %s: %w", p.ID, err)
	}
	var loop LoopMode
	if p.Loop != "" {
		if loop, err = loopModes.parse(p.Loop); err != nil {
			return PlayerState{}, fmt.Errorf("the loop mode of the player %s: %w", p.ID, err)
		}
	}
	var shuffle ShuffleMode
	if p.Shuffle != "" {
		if shuffle, err = shuffleModes.parse(p.Shuffle); err != nil {
			return PlayerState{}, fmt.Errorf("the shuffle mode of the player %s: %w", p.ID, err)
		}
	}
	return PlayerState{
		ID: p.ID, Identity: p.Identity, DesktopEntry: p.DesktopEntry, State: state,
		Title: p.Title, Artist: p.Artist, Album: p.Album, ArtURL: p.ArtURL, Length: intconv.Duration(p.LengthMS, time.Millisecond),
		Loop: loop, Shuffle: shuffle, Volume: p.Volume,
		CanSeek: p.CanSeek, CanGoNext: p.CanGoNext, CanGoPrevious: p.CanGoPrevious,
	}, nil
}

var (
	listed = dbusx.Property[[]PlayerState, []sentPlayer]{
		Name: "Players",
		Encode: func(players []PlayerState) []sentPlayer {
			sent := make([]sentPlayer, len(players))
			for i, p := range players {
				sent[i] = p.sent()
			}
			return sent
		},
		Decode: func(sent []sentPlayer) ([]PlayerState, error) {
			players := make([]PlayerState, len(sent))
			for i, p := range sent {
				var err error
				if players[i], err = p.received(); err != nil {
					return nil, err
				}
			}
			return players, nil
		},
	}
	activePlayer = dbusx.Plain[string]("ActivePlayer")
)

var players = dbusx.Record[Players](func(p *Players) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(listed, func(all []PlayerState) { p.All = all }),
		dbusx.OnProperty(activePlayer, func(id string) { p.Active = id }),
	}
})
