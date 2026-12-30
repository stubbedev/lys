package mailapi

import (
	"context"
	"fmt"
	"os"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type ReadState uint8

const (
	ReadAny ReadState = iota
	ReadUnread
	ReadSeen
)

type Filter struct {
	Read        ReadState
	Flagged     bool
	Attachments bool
	Since       int64
	Before      int64
}

func (f Filter) Valid() error {
	switch {
	case f.Read > ReadSeen:
		return fmt.Errorf("the read state %d is not one of %d to %d", f.Read, ReadAny, ReadSeen)
	case f.Since < 0 || f.Before < 0:
		return fmt.Errorf("the dates %d to %d are not both zero or later", f.Since, f.Before)
	case f.Since > 0 && f.Before > 0 && f.Since >= f.Before:
		return fmt.Errorf("the dates %d to %d are not a range", f.Since, f.Before)
	}
	return nil
}

type Cursor struct {
	Date int64
	ID   int64
}

func (c Cursor) First() bool { return c.ID == 0 }

func After(s Summary) Cursor { return Cursor{Date: s.Date, ID: s.ID} }

type Shown struct {
	Message     *os.File
	Remote      []string
	Attachments []Attachment
}

func (c Client) Page(ctx context.Context, account, folder string, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("a page of %d of account %s folder %q with %+v after %+v", limit, account, folder, f, after), "Page", account, folder, f, after, limit)
}

func (c Client) Inboxes(ctx context.Context, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("a page of %d of every inbox with %+v after %+v", limit, f, after), "Inboxes", f, after, limit)
}

func (c Client) Thread(ctx context.Context, thread int64, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("the first %d of thread %d", limit, thread), "Thread", thread, limit)
}

func (c Client) Envelope(ctx context.Context, id int64) (Envelope, error) {
	return ask[Envelope](ctx, c, fmt.Sprintf("the envelope of message %d", id), "Envelope", id)
}

func file(fd dbus.UnixFD, name string) (*os.File, error) {
	if fd < 0 {
		return nil, fmt.Errorf("%s: no file descriptor came", name)
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (c Client) Display(ctx context.Context, id int64) (Shown, error) {
	return c.display(ctx, id, "Display", "show message %d")
}

func (c Client) DisplayWithRemote(ctx context.Context, id int64) (Shown, error) {
	return c.display(ctx, id, "DisplayWithRemote", "show message %d with its remote pictures")
}

// RemotePictures are the pictures lys-mail fetches from addresses, the Remote
// of message id as Display shows it, for body.ReadPictures.
func (c Client) RemotePictures(ctx context.Context, id int64, addresses []string) (*os.File, error) {
	fd, err := ask[dbus.UnixFD](ctx, c, fmt.Sprintf("the remote pictures of message %d", id), "RemotePictures", id, addresses)
	if err != nil {
		return nil, err
	}
	return file(fd, fmt.Sprintf("message %d pictures", id))
}

func (c Client) display(ctx context.Context, id int64, method, what string) (Shown, error) {
	var fd dbus.UnixFD
	var blocked []string
	var attachments []Attachment
	if err := c.remote.Call(ctx, method, []any{&fd, &blocked, &attachments}, id); err != nil {
		return Shown{}, fmt.Errorf(what+": %w", id, err)
	}
	f, err := file(fd, fmt.Sprintf("message %d", id))
	if err != nil {
		return Shown{}, err
	}
	return Shown{Message: f, Remote: blocked, Attachments: attachments}, nil
}

func (c Client) Source(ctx context.Context, id int64) (*os.File, error) {
	fd, err := ask[dbus.UnixFD](ctx, c, fmt.Sprintf("the source of message %d", id), "Source", id)
	if err != nil {
		return nil, err
	}
	return file(fd, fmt.Sprintf("message %d source", id))
}

func (c Client) Attachment(ctx context.Context, id int64, part string) (*os.File, error) {
	fd, err := ask[dbus.UnixFD](ctx, c, fmt.Sprintf("part %q of message %d", part, id), "Attachment", id, part)
	if err != nil {
		return nil, err
	}
	return file(fd, fmt.Sprintf("message %d part %q", id, part))
}

type Moved struct {
	ID   int64
	From string
}

func (c Client) Flag(ctx context.Context, ids []int64, flagged bool) error {
	return c.tell(ctx, fmt.Sprintf("flag messages %v (%t)", ids, flagged), "Flag", ids, flagged)
}

func (c Client) Move(ctx context.Context, ids []int64, folder string) ([]Moved, error) {
	return ask[[]Moved](ctx, c, fmt.Sprintf("move messages %v to folder %q", ids, folder), "Move", ids, folder)
}

func (c Client) MoveTo(ctx context.Context, ids []int64, role Role) ([]Moved, error) {
	return ask[[]Moved](ctx, c, fmt.Sprintf("move messages %v to the %s folder", ids, role), "MoveTo", ids, role)
}

func (c Client) Search(ctx context.Context, terms string, f Filter, before int64, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("search %q with %+v before message %d", terms, f, before), "Search", terms, f, before, limit)
}

// Place is where a page of Find ends, the zero Place before the first. It is
// what the page before said, and nobody else makes one.
type Place struct {
	Before int64
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string
	Holding [][]string
}

// Found is a page of Find.
type Found struct {
	Messages []Summary
	// Parts is how many of the last of them have what was typed only within
	// their words. They are after all others, newest first as those are.
	Parts uint32
	Next  Place
}

// Find is Search for what a person types: where that finds too little it takes
// a word that no message has for a mistyped one, and then for a part of others.
func (c Client) Find(ctx context.Context, terms string, f Filter, at Place, limit uint32) (Found, error) {
	return ask[Found](ctx, c, fmt.Sprintf("find %q with %+v from %+v", terms, f, at), "Find", terms, f, at, limit)
}

func (c Client) From(ctx context.Context, addr string, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("a page of %d from %s with %+v after %+v", limit, addr, f, after), "From", addr, f, after, limit)
}

func (c Client) ByMessageID(ctx context.Context, messageID string) (int64, error) {
	return ask[int64](ctx, c, fmt.Sprintf("the message of Message-ID %q", messageID), "ByMessageID", messageID)
}

func (c Client) Delete(ctx context.Context, ids []int64) error {
	return c.tell(ctx, fmt.Sprintf("delete messages %v", ids), "Delete", ids)
}
