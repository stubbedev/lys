package apphost

import (
	"fmt"

	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"
)

// letterMM is the paper of the locales that have not A4, as glibc rounds it.
var letterMM = [2]uint32{216, 279}

// Paper is what the user's country prints on.
func Paper(env xdg.Env) (app.Paper, error) {
	locale := glibclocale.CategoryLocale(env, posixlocale.Paper)
	p, err := glibclocale.System(env).Paper(locale)
	if err != nil {
		return app.Paper{}, fmt.Errorf("the paper of %s: %w", locale, err)
	}
	if w, h := p.Millimetres(); [2]uint32{w, h} == letterMM {
		return app.PaperLetter, nil
	}
	return app.PaperA4, nil
}
