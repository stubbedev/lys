package mpris

import (
	"fmt"
	"strings"
)

// term is one value of an enumeration, by its word on Media1 and by what
// MPRIS calls it.
type term[E comparable] struct {
	value       E
	word, mpris string
}

// terms are an enumeration; what MPRIS calls by none of their names is the
// zero E.
type terms[E comparable] []term[E]

func (t terms[E]) of(v E) term[E] {
	for _, known := range t {
		if known.value == v {
			return known
		}
	}
	return term[E]{}
}

func (t terms[E]) called(mpris string) E {
	for _, known := range t {
		if known.mpris == mpris {
			return known.value
		}
	}
	var none E
	return none
}

func (t terms[E]) parse(word string) (E, error) {
	for _, known := range t {
		if known.word == word {
			return known.value, nil
		}
	}
	var none E
	return none, fmt.Errorf("%q is not one of %s", word, strings.Join(t.words(), ", "))
}

func (t terms[E]) words() []string {
	words := make([]string, len(t))
	for i, known := range t {
		words[i] = known.word
	}
	return words
}

// PlaybackState is the player's transport state.
type PlaybackState uint8

// Playback states.
const (
	StateStopped PlaybackState = iota
	StatePlaying
	StatePaused
)

var playbackStates = terms[PlaybackState]{
	{StatePlaying, "playing", "Playing"},
	{StatePaused, "paused", "Paused"},
	{StateStopped, "stopped", "Stopped"},
}

func (s PlaybackState) String() string { return playbackStates.of(s).word }

// MarshalText is the word for s.
func (s PlaybackState) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// StateFromString maps MPRIS's PlaybackStatus.
func StateFromString(status string) PlaybackState {
	return playbackStates.called(strings.TrimSpace(status))
}

// LoopMode is the player's LoopStatus; LoopUnsupported marks a player
// without the property or with an unknown value.
type LoopMode uint8

// Loop modes.
const (
	LoopUnsupported LoopMode = iota
	LoopNone
	LoopTrack
	LoopPlaylist
)

// loopModes are the modes a player can be set to.
var loopModes = terms[LoopMode]{
	{LoopNone, "none", "None"},
	{LoopTrack, "track", "Track"},
	{LoopPlaylist, "playlist", "Playlist"},
}

func (m LoopMode) String() string { return loopModes.of(m).word }

// MarshalText is the word for m, "" for LoopUnsupported.
func (m LoopMode) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

// Values is the word for each mode a player can be set to.
func (LoopMode) Values() []string { return loopModes.words() }

// UnmarshalText reads the word for a mode a player can be set to.
func (m *LoopMode) UnmarshalText(text []byte) error {
	mode, err := loopModes.parse(string(text))
	if err != nil {
		return fmt.Errorf("the loop mode %w", err)
	}
	*m = mode
	return nil
}

// ParseLoopMode maps MPRIS's LoopStatus.
func ParseLoopMode(status string) LoopMode { return loopModes.called(status) }

// Next is toggle_loop's cycle: None, Track, Playlist, None; false for
// an unsupported mode.
func (m LoopMode) Next() (LoopMode, bool) {
	switch m {
	case LoopNone:
		return LoopTrack, true
	case LoopTrack:
		return LoopPlaylist, true
	case LoopPlaylist:
		return LoopNone, true
	}
	return LoopUnsupported, false
}

// ShuffleMode is the player's Shuffle; ShuffleUnsupported marks a player
// without the property.
type ShuffleMode uint8

// Shuffle modes.
const (
	ShuffleUnsupported ShuffleMode = iota
	ShuffleOff
	ShuffleOn
)

var shuffleModes = terms[ShuffleMode]{
	{value: ShuffleOff, word: "off"},
	{value: ShuffleOn, word: "on"},
}

func (m ShuffleMode) String() string { return shuffleModes.of(m).word }

// MarshalText is the word for m, "" for ShuffleUnsupported.
func (m ShuffleMode) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func shuffleMode(on bool) ShuffleMode {
	if on {
		return ShuffleOn
	}
	return ShuffleOff
}
