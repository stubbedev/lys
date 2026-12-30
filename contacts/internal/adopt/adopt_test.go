package adopt

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

type marks map[string]bool

func (m marks) Marked(_ context.Context, folder string) (bool, error) { return m[folder], nil }

func (m marks) Mark(_ context.Context, folder string) error {
	m[folder] = true
	return nil
}

func folders(t *testing.T, s *service.Service) []contactsapi.Book {
	t.Helper()
	all, err := s.Books(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(b contactsapi.Book) bool { return b.Kind != contactsapi.Folder })
}

func TestTheFolderOfTheLauncherIsTakenOverOnce(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "contacts")
	for _, dir := range []string{"family", "empty", "work/old"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"family/a.vcf", "family/b.VCF", "work/old/c.vcard", "empty/notes.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("BEGIN:VCARD\nVERSION:3.0\nN:;;;;\nFN:"+name+"\nEND:VCARD\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := contactstest.New(t, time.Unix(0, 0), contactstest.Silent{})
	a := Adopter{To: s, Marks: marks{}, Home: home}
	if err := a.Folder(t.Context(), "~/contacts"); err != nil {
		t.Fatal(err)
	}
	got := folders(t, s)
	places := make([]string, len(got))
	for i, b := range got {
		places[i] = b.Place
	}
	slices.Sort(places)
	if want := []string{root, filepath.Join(root, "family"), filepath.Join(root, "work/old")}; !slices.Equal(places, want) {
		t.Fatalf("address books of %q, want %q", places, want)
	}
	if _, err := s.RemoveBook(t.Context(), got[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := a.Folder(t.Context(), "~/contacts"); err != nil || len(folders(t, s)) != 2 {
		t.Errorf("one that the user removed is back: %+v, %v", folders(t, s), err)
	}
}

func TestAFolderThatCannotBeTakenOverIsSaid(t *testing.T) {
	home := t.TempDir()
	s := contactstest.New(t, time.Unix(0, 0), contactstest.Silent{})
	a := Adopter{To: s, Marks: marks{}, Home: home}
	for value, want := range map[any]string{"~/none": "none", 5: "no path", "": ""} {
		err := a.Folder(t.Context(), value)
		if (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", value, err, want)
		}
	}
	if n := len(folders(t, s)); n != 0 {
		t.Errorf("%d were added", n)
	}
}

var errNoRoom = errors.New("no room")

// fullMarks remember nothing the first time.
type fullMarks struct {
	marks
	full bool
}

func (m *fullMarks) Mark(ctx context.Context, folder string) error {
	if m.full {
		m.full = false
		return errNoRoom
	}
	return m.marks.Mark(ctx, folder)
}

func TestAFolderThatIsTakenOverHalfwayIsFinishedNextTime(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "contacts"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := contactstest.New(t, time.Unix(0, 0), contactstest.Silent{})
	a := Adopter{To: s, Marks: &fullMarks{marks: marks{}, full: true}, Home: home}
	if err := a.Folder(t.Context(), "~/contacts"); !errors.Is(err, errNoRoom) {
		t.Fatalf("said %v", err)
	}
	if err := a.Folder(t.Context(), "~/contacts"); err != nil || len(folders(t, s)) != 1 {
		t.Errorf("there are %+v, %v", folders(t, s), err)
	}
}
