package wmipc

import (
	"fmt"
	"slices"
)

// ContentType is what a window's surface shows.
type ContentType uint8

// The content types.
const (
	ContentNone ContentType = iota
	ContentPhoto
	ContentVideo
	ContentGame
)

// ContentSource is who said what a window's surface shows.
type ContentSource uint8

// The content sources: the client, or a rule of the config.
const (
	ContentFromClient ContentSource = iota
	ContentFromRule
)

var (
	contentTypes   = [...]string{ContentNone: "none", ContentPhoto: "photo", ContentVideo: "video", ContentGame: "game"}
	contentSources = [...]string{ContentFromClient: "client", ContentFromRule: "rule"}
)

func parseName[E ~uint8](what string, names []string, text []byte) (E, error) {
	i := slices.Index(names, string(text))
	if i < 0 {
		return 0, fmt.Errorf("%s %q is none of %v", what, text, names)
	}
	return E(i), nil
}

// String is the type's name on the wire and in a config.
func (t ContentType) String() string { return contentTypes[t] }

// MarshalText is the type's name.
func (t ContentType) MarshalText() ([]byte, error) { return []byte(t.String()), nil }

// UnmarshalText parses a type's name.
func (t *ContentType) UnmarshalText(text []byte) (err error) {
	*t, err = parseName[ContentType]("content type", contentTypes[:], text)
	return err
}

// String is the source's name on the wire.
func (s ContentSource) String() string { return contentSources[s] }

// MarshalText is the source's name.
func (s ContentSource) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalText parses a source's name.
func (s *ContentSource) UnmarshalText(text []byte) (err error) {
	*s, err = parseName[ContentSource]("content source", contentSources[:], text)
	return err
}
