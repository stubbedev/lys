package mailapi

import (
	"context"
	"fmt"
	"os"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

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

func (c Client) Page(ctx context.Context, account, folder string, after Cursor, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("a page of %d of account %s folder %q after %+v", limit, account, folder, after), "Page", account, folder, after, limit)
}

func (c Client) Inboxes(ctx context.Context, after Cursor, limit uint32) ([]Summary, error) {
	return c.summaries(ctx, fmt.Sprintf("a page of %d of every inbox after %+v", limit, after), "Inboxes", after, limit)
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

func (c Client) Display(ctx context.Context, id int64, remote bool) (Shown, error) {
	var fd dbus.UnixFD
	var blocked []string
	var attachments []Attachment
	if err := c.obj.CallWithContext(ctx, Interface+".Display", 0, id, remote).Store(&fd, &blocked, &attachments); err != nil {
		return Shown{}, fmt.Errorf("%s: show message %d (remote content %t): %w", BusName, id, remote, err)
	}
	f, err := file(fd, fmt.Sprintf("message %d", id))
	if err != nil {
		return Shown{}, err
	}
	return Shown{Message: f, Remote: blocked, Attachments: attachments}, nil
}

func (c Client) Attachment(ctx context.Context, id int64, part string) (*os.File, error) {
	var fd dbus.UnixFD
	if err := c.obj.CallWithContext(ctx, Interface+".Attachment", 0, id, part).Store(&fd); err != nil {
		return nil, fmt.Errorf("%s: part %q of message %d: %w", BusName, part, id, err)
	}
	return file(fd, fmt.Sprintf("message %d part %q", id, part))
}
