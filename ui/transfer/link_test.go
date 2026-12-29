package transfer

import (
	"errors"
	"slices"
	"testing"
)

func TestLinksAreReadWithTheirTitles(t *testing.T) {
	for name, tc := range map[string]struct {
		data []byte
		want []Link
	}{
		"several":                    {EncodeLinks([]Link{{"Été  au\nlac 🏔", "lys:message/work/a@x"}, {"B", "https://b.example/"}}), []Link{{"Été au lac 🏔", "lys:message/work/a@x"}, {"B", "https://b.example/"}}},
		"a title without an address": {EncodeLinks([]Link{{"Dinner", ""}}), []Link{{"Dinner", ""}}},
		"an address alone":           {EncodeLinks([]Link{{"", "https://b.example/"}}), []Link{{"https://b.example/", "https://b.example/"}}},
		"ended by a zero":            {append(EncodeLinks([]Link{{"B", "https://b.example/"}}), 0, 0), []Link{{"B", "https://b.example/"}}},
		"nothing":                    {nil, nil},
		"half a character":           {[]byte{'a'}, nil},
	} {
		if got := ParseLinks(tc.data); !slices.Equal(got, tc.want) {
			t.Errorf("%s reads %q, want %q", name, got, tc.want)
		}
	}
}

func TestFilesAmongLinksAreFiles(t *testing.T) {
	web := Link{"B", "https://b.example/"}
	paths, rest := SplitFiles([]Link{{"a", "file:///tmp/a%20b"}, web, {"c", "file://elsewhere/c"}})
	if !slices.Equal(paths, []string{"/tmp/a b"}) || !slices.Equal(rest, []Link{web, {"c", "file://elsewhere/c"}}) {
		t.Errorf("files %q, links %q", paths, rest)
	}
}

func TestWhatIsMadeLaterIsMadeOnlyWhenItIsTaken(t *testing.T) {
	made := 0
	c := Merge(Later("a/b", func() ([]byte, error) { made++; return []byte("x"), nil }), Text("y"))
	if got, err := c.Bytes(TextMimes()[0]); err != nil || string(got) != "y" || made != 0 {
		t.Errorf("as text it is %q, %v, and was made %d times", got, err, made)
	}
	if got, err := c.Bytes("a/b"); err != nil || string(got) != "x" || made != 1 {
		t.Errorf("it is %q, %v, and was made %d times", got, err, made)
	}
	gone := errors.New("gone")
	if _, err := Later("a/b", func() ([]byte, error) { return nil, gone }).Bytes("a/b"); !errors.Is(err, gone) {
		t.Errorf("one that cannot be made says %v", err)
	}
}
