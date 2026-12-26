package launcher

import (
	"context"
	"fmt"
	"testing"

	engine "github.com/stubbedev/lys/shell/service/launcher"
)

func TestAStreamedPreviewShowsTheNewestPieceOncePerTurnOfTheLoop(t *testing.T) {
	for _, pieces := range []int{10, 1000} {
		var turn []func()
		l := &previewLoader{spawn: func(fn func()) { fn() }, invoke: func(fn func()) { turn = append(turn, fn) }}
		ctx, stop := context.WithCancel(t.Context())
		var shown []string
		preview := func() {
			l.fetch(ctx, nil, engine.Preview{Stream: func(_ context.Context, show func(engine.PreviewContent)) error {
				for i := range pieces {
					show(engine.PreviewContent{Text: fmt.Sprint("piece ", i+1)})
				}
				return nil
			}}, func(c engine.PreviewContent, err error) {
				if err != nil {
					t.Error(err)
				}
				shown = append(shown, c.Text)
			})
			for _, fn := range turn {
				fn()
			}
			turn = nil
		}
		preview()
		if want := fmt.Sprint("piece ", pieces); len(shown) != 1 || shown[0] != want {
			t.Errorf("%d pieces before the loop turned showed %d of them, the last %q; want %q alone", pieces, len(shown), shown[len(shown)-1], want)
		}
		stop()
		preview()
		if len(shown) != 1 {
			t.Errorf("a preview let go of showed %d pieces", len(shown)-1)
		}
	}
}
