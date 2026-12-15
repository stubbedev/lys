package groups

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

type RealLyrics struct {
	svc *lyrics.Service
}

func NewRealLyrics() *RealLyrics {
	dir := ""
	if cache, ok := xdg.OS.CacheDir(identity.Name); ok {
		dir = cache + "/lyrics"
	}
	return &RealLyrics{svc: lyrics.New(lyrics.Endpoint, dir)}
}

func (r *RealLyrics) Lyrics(ctx context.Context, artist, title, album string, lengthUS int64) (string, error) {
	l, err := r.svc.Get(ctx, lyrics.Track{
		Artist: artist, Title: title, Album: album,
		Length: timeDurationMicros(lengthUS),
	})
	if err != nil {
		return "", err
	}
	if !l.Found() {
		return "", errors.New("no lyrics found")
	}
	var b strings.Builder
	for _, line := range l.Lines {
		b.WriteString(line.Text)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func timeDurationMicros(us int64) (d durationAlias) { return durationAlias(us) * 1000 }
