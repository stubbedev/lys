package groups

import (
	"context"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

type RealMail struct {
	client mailapi.Client
	app    mailapi.App
}

func NewRealMail(conn *dbus.Conn) *RealMail {
	return &RealMail{client: mailapi.NewClient(conn), app: mailapi.NewApp(conn)}
}

func (r *RealMail) Accounts(ctx context.Context) ([]mailapi.Account, error) {
	return r.client.Accounts(ctx)
}

func (r *RealMail) Folders(ctx context.Context, account string) ([]mailapi.Folder, error) {
	return r.client.Folders(ctx, account)
}

func (r *RealMail) Page(ctx context.Context, account, folder string, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	return r.client.Page(ctx, account, folder, mailapi.Filter{}, after, limit)
}

func (r *RealMail) Inboxes(ctx context.Context, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	return r.client.Inboxes(ctx, mailapi.Filter{}, after, limit)
}

func (r *RealMail) NewestUnread(ctx context.Context, account, folder string, limit uint32) ([]mailapi.Summary, error) {
	return r.client.NewestUnread(ctx, account, folder, limit)
}

func (r *RealMail) Envelope(ctx context.Context, id int64) (mailapi.Envelope, error) {
	return r.client.Envelope(ctx, id)
}

func (r *RealMail) Body(ctx context.Context, id int64) (mailapi.Body, error) {
	return r.client.Body(ctx, id)
}

func (r *RealMail) Display(ctx context.Context, id int64, remote bool) ([]byte, error) {
	var shown mailapi.Shown
	var err error
	if remote {
		shown, err = r.client.DisplayWithRemote(ctx, id)
	} else {
		shown, err = r.client.Display(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = shown.Message.Close() }()
	return io.ReadAll(shown.Message)
}

func (r *RealMail) Thread(ctx context.Context, thread int64, limit uint32) ([]mailapi.Summary, error) {
	return r.client.Thread(ctx, thread, limit)
}

func (r *RealMail) Search(ctx context.Context, terms string, before int64, limit uint32) ([]mailapi.Summary, error) {
	return r.client.Search(ctx, terms, mailapi.Filter{}, before, limit)
}

func (r *RealMail) Source(ctx context.Context, id int64) ([]byte, error) {
	f, err := r.client.Source(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func (r *RealMail) Attachment(ctx context.Context, id int64, part string) ([]byte, error) {
	f, err := r.client.Attachment(ctx, id, part)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func (r *RealMail) MarkRead(ctx context.Context, ids []int64, read bool) error {
	return r.client.MarkRead(ctx, ids, read)
}

func (r *RealMail) Flag(ctx context.Context, ids []int64, flagged bool) error {
	return r.client.Flag(ctx, ids, flagged)
}

func (r *RealMail) Archive(ctx context.Context, ids []int64) error {
	return r.client.Archive(ctx, ids)
}

func (r *RealMail) Move(ctx context.Context, ids []int64, folder string) ([]mailapi.Moved, error) {
	return r.client.Move(ctx, ids, folder)
}

func (r *RealMail) MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error) {
	return r.client.MoveTo(ctx, ids, role)
}

func (r *RealMail) Delete(ctx context.Context, ids []int64) error {
	return r.client.Delete(ctx, ids)
}

func (r *RealMail) Sync(ctx context.Context, account string) error {
	return r.client.Sync(ctx, account)
}

func (r *RealMail) Identities(ctx context.Context) ([]mailapi.Identity, error) {
	return r.client.Identities(ctx)
}

func openDraftFiles(paths []string) ([]*os.File, []mailapi.DraftFile, error) {
	files := make([]*os.File, 0, len(paths))
	out := make([]mailapi.DraftFile, 0, len(paths))
	for _, path := range paths {
		f, err := os.Open(path) //nolint:gosec
		if err != nil {
			closeFiles(files)
			return nil, nil, fmt.Errorf("attachment %s: %w", path, err)
		}
		files = append(files, f)
		typ := mime.TypeByExtension(filepath.Ext(path))
		if typ == "" {
			typ = "application/octet-stream"
		}
		out = append(out, mailapi.DraftFile{
			Name: filepath.Base(path), Type: typ, Data: dbus.UnixFD(int32(f.Fd())), //nolint:gosec
		})
	}
	return files, out, nil
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}

func (r *RealMail) SaveDraft(ctx context.Context, d mailapi.Draft, paths []string) (mailapi.Saved, error) {
	files, draftFiles, err := openDraftFiles(paths)
	if err != nil {
		return mailapi.Saved{}, err
	}
	defer closeFiles(files)
	d.Files = draftFiles
	return r.client.SaveDraft(ctx, d)
}

func (r *RealMail) Draft(ctx context.Context, id int64) (mailapi.Resumed, error) {
	return r.client.Draft(ctx, id)
}

func (r *RealMail) Send(ctx context.Context, d mailapi.Draft, paths []string) ([]string, error) {
	files, draftFiles, err := openDraftFiles(paths)
	if err != nil {
		return nil, err
	}
	defer closeFiles(files)
	d.Files = draftFiles
	return r.client.Send(ctx, d)
}

func (r *RealMail) Open(ctx context.Context, id int64) error {
	return r.app.Open(ctx, id, "")
}

func (r *RealMail) Compose(ctx context.Context, to, paths []string, token string) error {
	files, draftFiles, err := openDraftFiles(paths)
	if err != nil {
		return err
	}
	defer closeFiles(files)
	handed := make([]mailapi.File, len(draftFiles))
	for i, f := range draftFiles {
		handed[i] = f.File
	}
	return r.app.Compose(ctx, mailapi.NewMessage{To: to, Files: handed}, token)
}
