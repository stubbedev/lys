package mail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
)

type fakeDisplay struct {
	messages map[int64]string
	remote   []int64
}

func tempWith(text string) (*os.File, error) {
	f, err := os.CreateTemp("", "shown-")
	if err != nil {
		return nil, err
	}
	_ = os.Remove(f.Name())
	if _, err := f.WriteString(text); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

func (f *fakeDisplay) show(id int64, suffix string) (mailapi.Shown, error) {
	text, ok := f.messages[id]
	if !ok {
		return mailapi.Shown{}, mailError(dbus.Error{Name: mailapi.ErrNoSuchMessage, Body: []any{"gone"}})
	}
	file, err := tempWith(text + suffix)
	if err != nil {
		return mailapi.Shown{}, err
	}
	return mailapi.Shown{Message: file, Remote: []string{"https://example.org/p.png"}, Attachments: []mailapi.Attachment{{Part: "2", Name: "a.pdf", Size: 3}}}, nil
}

func (f *fakeDisplay) Display(_ context.Context, id int64) (mailapi.Shown, error) {
	return f.show(id, "")
}

func (f *fakeDisplay) DisplayWithRemote(_ context.Context, id int64) (mailapi.Shown, error) {
	f.remote = append(f.remote, id)
	return f.show(id, " with pictures")
}

func (f *fakeDisplay) Attachment(_ context.Context, id int64, part string) (*os.File, error) {
	if _, ok := f.messages[id]; !ok || part != "2" {
		return nil, fmt.Errorf("message %d part %s: %w", id, part, ErrMessageGone)
	}
	return tempWith("pdf")
}

func shelver(t *testing.T) (Shelver, *fakeDisplay) {
	t.Helper()
	s, err := shelf.Open(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	d := &fakeDisplay{messages: map[int64]string{7: "Hello"}}
	return NewShelver(d, s), d
}

func TestAShownMessageIsShelvedAsLysMailMadeItWithItsPicturesOnlyWhenAsked(t *testing.T) {
	s, d := shelver(t)
	ctx := context.Background()
	shown, err := s.Show(ctx, 7, "Lunch", PicturesBlocked)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(shown.Path); err != nil || string(data) != "Hello" || filepath.Base(shown.Path) != "Lunch.eml" || len(shown.Remote) != 1 || len(shown.Attachments) != 1 {
		t.Fatalf("shown %+v holding %q (%v)", shown, data, err)
	}
	if len(d.remote) != 0 {
		t.Fatalf("a blocked show fetched pictures for %v", d.remote)
	}
	with, err := s.Show(ctx, 7, "Lunch", PicturesShown)
	if data, rerr := os.ReadFile(with.Path); err != nil || rerr != nil || !strings.HasSuffix(string(data), "with pictures") {
		t.Fatalf("shown with pictures %q: %v %v", data, err, rerr)
	}
	if err := s.Discard(shown.Path); err != nil {
		t.Fatal(err)
	}
}

func TestAMessageGoneSaysSoAndShelvesNothing(t *testing.T) {
	s, _ := shelver(t)
	if _, err := s.Show(context.Background(), 8, "x", PicturesBlocked); !errors.Is(err, ErrMessageGone) {
		t.Fatalf("showing a message gone: %v", err)
	}
	if _, err := s.Attachment(context.Background(), 8, mailapi.Attachment{Part: "2", Name: "a.pdf"}); !errors.Is(err, ErrMessageGone) {
		t.Fatalf("an attachment of a message gone: %v", err)
	}
	path, err := s.Attachment(context.Background(), 7, mailapi.Attachment{Part: "2", Name: "../a.pdf"})
	if data, rerr := os.ReadFile(path); err != nil || rerr != nil || string(data) != "pdf" || filepath.Base(path) != "a.pdf" {
		t.Fatalf("attachment at %s holds %q: %v %v", path, data, err, rerr)
	}
}
