package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlwidget"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// forwarded is the message a forward carries below its text, as its sender laid
// it out.
type forwarded struct {
	body.Forward
	// id is the message it is read from: the one forwarded, whose subject is
	// subject, or a draft, whole false, which has it in part.
	id      int64
	subject string
	whole   bool
}

// pictures are the Content-IDs of those the forwarded message shows, nil for
// none forwarded.
func (f *forwarded) pictures() []string {
	if f == nil {
		return nil
	}
	return f.Pictures
}

// under is the draft d with the message forwarded below its text.
func (f *forwarded) under(d mailapi.Draft) (mailapi.Draft, error) {
	if f == nil {
		return d, nil
	}
	page, err := f.Below(d.HTML)
	if err != nil {
		return mailapi.Draft{}, err
	}
	d.HTML, d.Text = page, d.Text+"\n"+f.Text
	return d, nil
}

// forwardPane shows the message forwarded, under the text written above it.
type forwardPane struct {
	root *widget.Box
	view *htmlwidget.View
	page *htmlwidget.Page
	mem  memory.Shared
}

func (m *composer) newForwardPane() *forwardPane {
	t := locale.T()
	p := &forwardPane{}
	p.view = htmlwidget.New(htmlwidget.Config{Scale: func() float64 { return m.cfg.Scale }, OnLink: func(string) {}, OnReading: func(htmlview.Reading) {}, Invoke: m.cfg.Host.Invoke, Log: m.cfg.Log, Font: m.cfg.Font})
	p.view.AddClass("mail-reader-view")
	p.view.SetAccessibleName(t.Get("mail-compose-forwarded"))
	p.page = htmlwidget.NewPage(p.view, m.cfg.space(measure))
	bar := widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceSM), 0)
	bar.SetPadding(m.rowPadding())
	bar.AddClass("mail-compose-row")
	label := widget.NewLabel(m.cfg.face(styling.Body), t.Get("mail-compose-forwarded"), 0)
	label.AddClass(css.DimLabel)
	bar.AppendAligned(label, true, widget.AlignCenter)
	if m.forward.whole {
		name := t.Get("mail-compose-forward-attach")
		bar.AppendAligned(m.iconButton(attachIcon, name, name, m.attachForwarded), false, widget.AlignCenter)
	}
	name := t.Get("mail-compose-forward-remove")
	bar.AppendAligned(m.iconButton(symbolic.Close, name, name, func() { m.withoutForwarded() }), false, widget.AlignCenter)
	p.root = widget.NewBox(widget.Column, 0, 0)
	p.root.AddClass("mail-compose-forwarded")
	p.root.Append(widget.NewSeparator(widget.Horizontal), false)
	p.root.Append(bar, false)
	p.root.Append(p.page, true)
	return p
}

func (p *forwardPane) close() error {
	doc := p.view.Document()
	p.view.Show(nil)
	if doc == nil {
		return p.mem.Close()
	}
	return errors.Join(doc.Close(), p.mem.Close())
}

// showForwarded lays the message forwarded out as the reader does, with the
// pictures it carries and then with the remote ones.
func (m *composer) showForwarded() {
	f, p, mail, files := m.forward, m.forwardPane, m.cfg.Mail, m.cfg.Files
	at := bodyview.Layout{Look: htmlwidget.LookOf(widget.Current(), m.cfg.Scale), Host: htmlview.Host{Fonts: m.cfg.Fonts, Memory: &p.mem}, At: p.page.ViewportIn(m.root.Bounds().W), Zone: m.cfg.Zone}
	var shown []attached
	for _, a := range m.attached {
		if slices.Contains(f.Pictures, a.cid) {
			shown = append(shown, *a)
		}
	}
	type laid struct {
		bodyview.Message
		remote []string
	}
	off(m, func(ctx context.Context) (laid, error) {
		pictures := map[string][]byte{}
		for _, a := range shown {
			data, err := a.content(ctx, files, mail)
			if err != nil {
				return laid{}, err
			}
			pictures[a.cid] = data
		}
		form, err := bodyview.Forwarded(f.Forward, pictures)
		if err != nil {
			return laid{}, err
		}
		out, err := form.LayOut(ctx, at)
		return laid{out, form.Remote()}, err
	}, func(l laid, err error) {
		if err = errors.Join(err, l.LayoutErr); err != nil {
			m.cfg.Log.Printf("mail: show the message %d that is forwarded: %v", f.id, err)
		}
		if l.Document == nil || m.ctx.Err() != nil {
			return
		}
		p.view.Show(l.Document)
		if len(l.remote) > 0 {
			off(m, func(ctx context.Context) (map[string][]byte, error) {
				return remotePictures(ctx, mail, f.id, l.remote)
			}, func(pictures map[string][]byte, err error) {
				if m.ctx.Err() != nil {
					return
				}
				if err := errors.Join(err, l.Document.Supply(pictures)); err != nil {
					m.cfg.Log.Printf("mail: message %d: its remote pictures: %v", f.id, err)
				}
			})
		}
	})
}

// withoutForwarded takes the message forwarded out, which the toast that says
// so puts back.
func (m *composer) withoutForwarded() {
	f := m.forward
	m.setForwarded(nil)
	m.cfg.Host.Toast(locale.T().Get("mail-compose-forward-removed"), func() {
		if m.ctx.Err() == nil {
			m.setForwarded(f)
		}
	})
}

func (m *composer) setForwarded(f *forwarded) {
	m.forward = f
	m.forwardPane.root.SetVisible(f != nil)
	m.mark()
}

// attachForwarded attaches the message forwarded as a file, in place of its
// showing below the text.
func (m *composer) attachForwarded() {
	f, mail, onShelf := m.forward, m.cfg.Mail, m.cfg.Shelf
	off(m, func(ctx context.Context) (string, error) {
		src, err := mail.Source(ctx, f.id)
		if err != nil {
			return "", err
		}
		defer func() { _ = src.Close() }()
		return onShelf.Message(f.id, f.subject, src)
	}, func(path string, err error) {
		if err != nil {
			m.fail("mail-compose-attach-failed", fmt.Errorf("attach message %d: %w", f.id, err))
			return
		}
		m.take([]string{path}, func(*attached) bool { return false }, func() { m.setForwarded(nil) })
	})
}

// content is what the file a holds.
func (a attached) content(ctx context.Context, files LocalFiles, mail Mail) ([]byte, error) {
	open := func() (*os.File, error) { return mail.Attachment(ctx, a.part.Message, a.part.Part) }
	if a.local() {
		open = func() (*os.File, error) { return files.Open(a.path) }
	}
	f, err := open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, compose.MaxAttached+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", a.name, err)
	}
	return data, nil
}

// remotePictures are the pictures at addresses, those of message id.
func remotePictures(ctx context.Context, mail Mail, id int64, addresses []string) (map[string][]byte, error) {
	f, err := mail.RemotePictures(ctx, id, addresses)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return bodyview.Pictures(ctx, f)
}

// forwardedOf is the message a draft carries below its text, nil for none, and
// the draft without it.
func forwardedOf(d mailapi.Draft) (mailapi.Draft, *forwarded, error) {
	if d.HTML == "" {
		return d, nil, nil
	}
	written, f, ok, err := body.CutForward(d.HTML)
	if err != nil || !ok {
		return d, nil, err
	}
	d.HTML = written
	return d, &forwarded{Forward: f, id: d.Replaces}, nil
}
