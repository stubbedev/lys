package demux

import (
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/alacconfig"
)

// takeALACCookie makes t's Config the magic cookie of an ALAC track,
// and its rate and channels those the cookie gives.
func (t *Track) takeALACCookie(cookie []byte) error {
	cfg, err := alacconfig.Parse(cookie)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	t.Config, t.SampleRate, t.Channels = cookie, cfg.SampleRate, cfg.Channels
	return nil
}
