package layouts

import (
	"context"
	"log"
	"os"

	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xkb"
)

func LabeledOnSystem(names []string) ([]Layout, error) {
	return Labeled(names, xkb.NewContext(os.Getenv, xkb.OSFiles{}).IncludePaths())
}

func Switcher(mode string, wm *wmclient.Client) func(steps int) {
	if !wm.Found() {
		return nil
	}
	return func(steps int) {
		go func() {
			for range steps {
				if err := wm.Dispatch(context.Background(), "nextlayout"); err != nil {
					log.Printf("%s: switch the keyboard layout: %v", mode, err)
					return
				}
			}
		}()
	}
}
