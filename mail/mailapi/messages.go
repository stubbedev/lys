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

func (c Client) summaries(ctx context.Context, what, method string, args ...any) ([]Summary, error) {
	var out []Summary
	if err := c.obj.CallWithContext(ctx, Interface+"."+method, 0, args...).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: %s: %w", BusName, what, err)
	}
	return out, nil
}

func (c Client) Page(ctx context.Context, account, folder string, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("a page of %d of account %s folder %q with %+v after %+v", limit, account, folder, f, after), "Page", account, folder, f, after, limit)
}

func (c Client) Inboxes(ctx context.Context, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("a page of %d of every inbox with %+v after %+v", limit, f, after), "Inboxes", f, after, limit)
}

func (c Client) Thread(ctx context.Context, thread int64, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("the first %d of thread %d", limit, thread), "Thread", thread, limit)
}

func (c Client) Envelope(ctx context.Context, id int64) (Envelope, error) {
	var out Envelope
	if err := c.obj.CallWithContext(ctx, Interface+".Envelope", 0, id).Store(&out); err != nil {
		return Envelope{}, fmt.Errorf("%s: the envelope of message %d: %w", BusName, id, err)
	}
	return out, nil
}

func file(fd dbus.UnixFD, name string) (*os.File, error) {
	if fd < 0 {
		return nil, fmt.Errorf("%s: %s: no file descriptor came", BusName, name)
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (c Client) Display(ctx context.Context, id int64) (Shown, error) {
	return c.display(ctx, id, "Display", "show message %d")
}

func (c Client) DisplayWithRemote(ctx context.Context, id int64) (Shown, error) {
	return c.display(ctx, id, "DisplayWithRemote", "show message %d with its remote pictures")
}

func (c Client) display(ctx context.Context, id int64, method, what string) (Shown, error) {
	var fd dbus.UnixFD
	var blocked []string
	var attachments []Attachment
	if err := c.obj.CallWithContext(ctx, Interface+"."+method, 0, id).Store(&fd, &blocked, &attachments); err != nil {
		return Shown{}, fmt.Errorf("%s: "+what+": %w", BusName, id, err)
	}
	f, err := file(fd, fmt.Sprintf("message %d", id))
	if err != nil {
		return Shown{}, err
	}
	return Shown{Message: f, Remote: blocked, Attachments: attachments}, nil
}

func (c Client) Source(ctx context.Context, id int64) (*os.File, error) {
	var fd dbus.UnixFD
	if err := c.obj.CallWithContext(ctx, Interface+".Source", 0, id).Store(&fd); err != nil {
		return nil, fmt.Errorf("%s: the source of message %d: %w", BusName, id, err)
	}
	return file(fd, fmt.Sprintf("message %d source", id))
}

func (c Client) Attachment(ctx context.Context, id int64, part string) (*os.File, error) {
	var fd dbus.UnixFD
	if err := c.obj.CallWithContext(ctx, Interface+".Attachment", 0, id, part).Store(&fd); err != nil {
		return nil, fmt.Errorf("%s: part %q of message %d: %w", BusName, part, id, err)
	}
	return file(fd, fmt.Sprintf("message %d part %q", id, part))
}

type Moved struct {
	ID   int64
	From string
}

func (c Client) Flag(ctx context.Context, ids []int64, flagged bool) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Flag", 0, ids, flagged).Err; err != nil {
		return fmt.Errorf("%s: flag messages %v (%t): %w", BusName, ids, flagged, err)
	}
	return nil
}

func (c Client) moved(ctx context.Context, what, method string, args ...any) ([]Moved, error) {
	var out []Moved
	if err := c.obj.CallWithContext(ctx, Interface+"."+method, 0, args...).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: %s: %w", BusName, what, err)
	}
	return out, nil
}

func (c Client) Move(ctx context.Context, ids []int64, folder string) ([]Moved, error) {
	return c.moved(ctx, fmt.Sprintf("move messages %v to folder %q", ids, folder), "Move", ids, folder)
}

func (c Client) MoveTo(ctx context.Context, ids []int64, role Role) ([]Moved, error) {
	return c.moved(ctx, fmt.Sprintf("move messages %v to the %s folder", ids, role), "MoveTo", ids, role)
}

func (c Client) Search(ctx context.Context, terms string, f Filter, before int64, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("search %q with %+v before message %d", terms, f, before), "Search", terms, f, before, limit)
}

func (c Client) From(ctx context.Context, addr string, f Filter, after Cursor, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("a page of %d from %s with %+v after %+v", limit, addr, f, after), "From", addr, f, after, limit)
}

func (c Client) Addresses(ctx context.Context, terms string, limit uint32) ([]Address, error) {
	var out []Address
	if err := c.obj.CallWithContext(ctx, Interface+".Addresses", 0, terms, limit).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: %d addresses matching %q: %w", BusName, limit, terms, err)
	}
	return out, nil
}

func (c Client) ByMessageID(ctx context.Context, messageID string) (int64, error) {
	var id int64
	if err := c.obj.CallWithContext(ctx, Interface+".ByMessageID", 0, messageID).Store(&id); err != nil {
		return 0, fmt.Errorf("%s: the message of Message-ID %q: %w", BusName, messageID, err)
	}
	return id, nil
}

func (c Client) Delete(ctx context.Context, ids []int64) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Delete", 0, ids).Err; err != nil {
		return fmt.Errorf("%s: delete messages %v: %w", BusName, ids, err)
	}
	return nil
}
