package client

import (
	"math"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	iconPx   = 16
	sidebarW = 240
	listW    = 400
	// composeReaderW is the reader's width beside a message being
	// written.
	composeReaderW = 320
)

func (cfg Config) face(role styling.TextRole) widget.TextFace {
	return widget.TextFace{Font: cfg.Font, Px: widgets.TextPx(role, cfg.Scale)}
}

func (cfg Config) space(r tokens.Rem) int {
	return int(math.Round(r.Px(widget.RootFontSize(), cfg.Scale)))
}

func (cfg Config) px(n int) int { return int(math.Round(float64(n) * cfg.Scale)) }

func (cfg Config) icon(name string) *widget.Icon { return widget.NewThemeIcon(name, cfg.px(iconPx)) }
