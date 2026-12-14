package mail

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
)

// Displayer is lys-mail's messages as it makes them safe to show.
type Displayer interface {
	Display(ctx context.Context, id int64) (mailapi.Shown, error)
	DisplayWithRemote(ctx context.Context, id int64) (mailapi.Shown, error)
	Attachment(ctx context.Context, id int64, part string) (*os.File, error)
}

// Pictures is whether a message shows its remote pictures.
type Pictures uint8

// A message's remote pictures stay blocked, or are fetched.
const (
	PicturesBlocked Pictures = iota
	PicturesShown
)

// Shown is a message as lys-mail made it safe to show, kept as a file
// the shared preview shows through lys-docthumb, so no message HTML is
// read in the shell's process: Path, the remote pictures it blocked,
// and the attachments it carries.
type Shown struct {
	Path        string
	Remote      []string
	Attachments []mailapi.Attachment
}

// Shelver keeps what lys-mail shows on a shelf of the shell's own.
type Shelver struct {
	mail  Displayer
	shelf *shelf.Shelf
}

// NewShelver keeps mail's messages and attachments on s.
func NewShelver(mail Displayer, s *shelf.Shelf) Shelver { return Shelver{mail: mail, shelf: s} }

// Show shelves message id as lys-mail shows it, its remote pictures as
// p says, named for subject.
func (s Shelver) Show(ctx context.Context, id int64, subject string, p Pictures) (Shown, error) {
	display := s.mail.Display
	if p == PicturesShown {
		display = s.mail.DisplayWithRemote
	}
	shown, err := display(ctx, id)
	if err != nil {
		return Shown{}, err
	}
	defer func() { _ = shown.Message.Close() }()
	if subject == "" {
		subject = strconv.FormatInt(id, 10)
	}
	path, err := s.shelf.Message(id, subject, shown.Message)
	if err != nil {
		return Shown{}, fmt.Errorf("show message %d: %w", id, err)
	}
	return Shown{Path: path, Remote: shown.Remote, Attachments: shown.Attachments}, nil
}

// Attachment shelves attachment a of message id, decoded.
func (s Shelver) Attachment(ctx context.Context, id int64, a mailapi.Attachment) (string, error) {
	f, err := s.mail.Attachment(ctx, id, a.Part)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	path, err := s.shelf.Attachment(id, a.Part, a.Name, f)
	if err != nil {
		return "", fmt.Errorf("message %d: %w", id, err)
	}
	return path, nil
}

// Discard takes a shelved file off the shelf.
func (s Shelver) Discard(path string) error { return s.shelf.Discard(path) }
