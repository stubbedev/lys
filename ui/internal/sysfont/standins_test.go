package sysfont

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

func TestTheKindOfAFamilyIsKnownWhereItIsNotInstalled(t *testing.T) {
	for want, families := range map[string][]string{
		"sans-serif": {
			"Helvetica", "Helvetica Neue LT Sans", "Arial", "Calibri", "Verdana", "Tahoma", "Trebuchet MS",
			"-apple-system", "BlinkMacSystemFont", "SF Pro Text", "Segoe UI", "segoe ui", "Open Sans", "MS Sans Serif", "Comic Sans MS",
		},
		"serif":     {"Times New Roman", "Times", "Georgia", "Cambria", "Palatino", "Book Antiqua", "Garamond", "PT Serif"},
		"monospace": {"Menlo", "Monaco", "Consolas", "Courier New", "Courier", "SFMono-Regular", "SF Mono", "Fira Code", "Noto Sans Mono"},
		"":          {"Lato", "Aptos", "Monotype Corsiva", ""},
	} {
		for _, family := range families {
			if got, ok := Class(family); got != want || ok != (want != "") {
				t.Errorf("%q is %q (known %v), want %q", family, got, ok, want)
			}
		}
	}
}

func TestAFamilyOfTheSameMetricsStandsInForOneNotInstalled(t *testing.T) {
	standIn, own := fixture(t, "Cantarell-Regular.ttf"), fixture(t, "Quicksand-VF.ttf")
	drawnWith := func(s *store, family string) []byte {
		t.Helper()
		faces, err := s.familyFaces(family)
		if err != nil || len(faces) > 1 {
			t.Fatalf("%s gave %d faces (%v)", family, len(faces), err)
		}
		if len(faces) == 0 {
			return nil
		}
		data, err := faces[0].Data()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for family, name := range map[string]string{"Helvetica": "liberationsans", "Arial": "liberationsans", "Calibri": "carlito", "Cambria": "caladea"} {
		s := fixtureStore(t, standIn, own)
		if got := drawnWith(s, family); got != nil {
			t.Errorf("%s with no stand-in installed gave a %d-byte file", family, len(got))
		}
		s.db.installed[name] = s.db.installed["cantarell"]
		if got := drawnWith(s, family); !slices.Equal(got, standIn) {
			t.Errorf("%s with %s installed gave a %d-byte file, want that family's", family, name, len(got))
		}
		s.db.installed[font.NormalizeFamily(family)] = s.db.installed["quicksand"]
		if got := drawnWith(s, family); !slices.Equal(got, own) {
			t.Errorf("%s, installed itself, gave a %d-byte file, want its own", family, len(got))
		}
	}
	s := fixtureStore(t, standIn, own)
	for _, family := range []string{"Verdana", "Menlo", "sans-serif", "No Such Family"} {
		if got := drawnWith(s, family); got != nil {
			t.Errorf("%s, with no family of its metrics, gave a %d-byte file", family, len(got))
		}
	}
}

func TestCursiveAndFantasyAreTheFirstInstalledFamilyOfTheirKind(t *testing.T) {
	script, display := fixture(t, "Cantarell-Regular.ttf"), fixture(t, "Quicksand-VF.ttf")
	for _, tc := range []struct {
		generic   string
		installed map[string]string
		want      []byte
	}{
		{"cursive", map[string]string{"comicsansms": "cantarell"}, script},
		{"cursive", map[string]string{"comicsansms": "cantarell", "z003": "quicksand"}, script},
		{"cursive", map[string]string{"z003": "quicksand"}, display},
		{"fantasy", map[string]string{"impact": "quicksand"}, display},
		{"Fantasy", map[string]string{"impact": "quicksand"}, display},
		{"cursive", map[string]string{"impact": "quicksand"}, nil},
		{"fantasy", map[string]string{"comicsansms": "cantarell"}, nil},
		{"cursive", nil, nil},
		{"math", map[string]string{"impact": "quicksand", "comicsansms": "cantarell"}, nil},
	} {
		s := fixtureStore(t, script, display)
		if _, err := s.fontmap(t.Context()); err != nil {
			t.Fatal(err)
		}
		for name, face := range tc.installed {
			s.db.installed[name] = s.db.installed[face]
		}
		faces, err := s.familyFaces(tc.generic)
		if err != nil {
			t.Fatal(err)
		}
		var got []byte
		if len(faces) > 0 {
			if got, err = faces[0].Data(); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s with %v installed gave a %d-byte file, want one of %d", tc.generic, tc.installed, len(got), len(tc.want))
		}
	}
}
