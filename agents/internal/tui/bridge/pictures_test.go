package bridge

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/urischeme"
)

func TestPicturesAreFoundByTheirPaths(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "p")
	if err := os.MkdirAll(filepath.Join(dir, "folder.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"p/shot.png", "p/two words.png", "p/notes.txt", "own.jpg"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	huge := filepath.Join(dir, "huge.png")
	if err := os.WriteFile(huge, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(huge, agentsapi.MaxFile+1); err != nil {
		t.Fatal(err)
	}
	shot, words, own := filepath.Join(dir, "shot.png"), filepath.Join(dir, "two words.png"), filepath.Join(home, "own.jpg")
	for text, want := range map[string][]string{
		"See shot.png.":                     {shot},
		"See `shot.png` and @shot.png":      {shot},
		"![the shot](shot.png)":             {shot},
		"at " + shot + ", and ~/own.jpg!":   {shot, own},
		`two\ words.png`:                    {words},
		`"two words.png"`:                   {words},
		urischeme.File + shot:               {shot},
		"https://example.org/shot.png":      nil,
		urischeme.File + "elsewhere" + shot: nil,
		"missing.png, notes.txt, huge.png":  nil,
		"folder.png":                        nil,
		"nothing is named here, not a .png": nil,
	} {
		t.Run(text, func(t *testing.T) {
			var got []string
			for _, p := range picturesIn(text, dir, home) {
				got = append(got, p.Path)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("found %q, not %q", got, want)
			}
		})
	}
}

func TestAMessageShowsOnlySoManyPictures(t *testing.T) {
	dir := t.TempDir()
	var names []string
	for i := range maxNamed + 1 {
		names = append(names, strconv.Itoa(i)+".png")
		if err := os.WriteFile(filepath.Join(dir, names[i]), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(picturesIn(strings.Join(names, " "), dir, dir)); got != maxNamed {
		t.Errorf("shows %d, not %d", got, maxNamed)
	}
}
