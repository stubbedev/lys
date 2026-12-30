package client

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/qrcode"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/assetfile"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/vcard"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	extension = ".vcf"
	// codeLook is the side that a picture is looked for a code in at.
	codeLook = 1600
	// codeResolution is how many pixels a code is made of at most.
	codeResolution = 1024
)

// Disk is the Files of the machine. Share is where files for others to read soon
// are, for as long as the login.
type Disk struct{ Shared string }

// Read implements Files.
func (Disk) Read(path string) ([]byte, error) { return assetfile.Read(path, contactsapi.MaxFile) }

// Write implements Files.
func (Disk) Write(path string, data []byte) error { return atomicfile.WriteFile(path, data, 0o644) }

// Share implements Files.
func (d Disk) Share(name string, data []byte) (string, error) {
	if err := os.MkdirAll(d.Shared, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(d.Shared, name)
	return path, atomicfile.WriteFile(path, data, 0o600)
}

// fileName is what the file of people is called.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == filepath.Separator || r < ' ' {
			return '-'
		}
		return r
	}, strings.TrimLeft(name, "."))
	if name == "" {
		name = locale.T().Get("contacts-title")
	}
	return name + extension
}

// export saves the people that are picked as a file.
func (c *Client) export() {
	ids := c.picked()
	c.exportAs(c.pickedName(), func(ctx context.Context) ([]byte, error) { return c.cfg.Service.Export(ctx, ids) })
}

// pickedName is the name of the one who is picked, "" for several.
func (c *Client) pickedName() string {
	if d := c.page.card(); d != nil {
		return d.person.Name
	}
	return ""
}

// exportPlace saves everyone who is listed as a file.
func (c *Client) exportPlace() {
	p, service := c.place(), c.cfg.Service
	c.exportAs(c.title(p), func(ctx context.Context) ([]byte, error) {
		switch p.Kind {
		case PlaceBook:
			return service.ExportBook(ctx, contactsapi.BookID(p.ID))
		case PlaceGroup:
			all, err := service.AllPeople(ctx, p.filter())
			if err != nil {
				return nil, err
			}
			if len(all) == 0 {
				return nil, contactsapi.ErrNoContact
			}
			ids := make([]contactsapi.CardID, len(all))
			for i, s := range all {
				ids[i] = s.ID
			}
			return service.Export(ctx, ids)
		default:
			return service.Export(ctx, nil)
		}
	})
}

func (c *Client) exportAs(name string, read func(ctx context.Context) ([]byte, error)) {
	c.cfg.Host.SaveFile(locale.T().Get("contacts-export"), fileName(name), func(path string) { c.saveTo(path, read) })
}

func (c *Client) saveTo(path string, read func(ctx context.Context) ([]byte, error)) {
	ask(c, func(ctx context.Context) (struct{}, error) {
		data, err := read(ctx)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, c.cfg.Files.Write(path, data)
	}, func(_ struct{}, err error) {
		if err != nil {
			c.failed(locale.T().Get("contacts-export-failed"), err, func() { c.saveTo(path, read) })
			return
		}
		c.cfg.Host.Toast(locale.T().Get("contacts-exported", i18n.Str("file", filepath.Base(path))), nil)
	})
}

// addressOf is the link that leads to a person.
func addressOf(id contactsapi.CardID) link.Address {
	return link.Address{Kind: link.Contact, ID: string(id)}
}

// shared is people as others take them: links to them, the addresses to write
// to, and a file and their cards, which are only read once somebody takes them.
func (c *Client) shared(who []contactsapi.Summary) transfer.Content {
	ids := make([]contactsapi.CardID, len(who))
	links := make([]transfer.Link, len(who))
	var to []string
	for i, s := range who {
		ids[i] = s.ID
		links[i] = transfer.Link{Title: s.Name, Address: addressOf(s.ID).String()}
		if s.Email != "" {
			to = append(to, mailbox(s.Name, s.Email))
		}
	}
	name := ""
	if len(who) == 1 {
		name = who[0].Name
	}
	file := fileName(name)
	text := strings.Join(to, ", ")
	return transfer.Content{
		Mimes: append([]string{mediatype.TitledLink, mediatype.URIList, mediatype.VCard}, transfer.TextMimes()...),
		Write: func(mime string, w io.Writer) error {
			if transfer.IsTextMime(mime) {
				_, err := io.WriteString(w, text)
				return err
			}
			if mime == mediatype.TitledLink {
				_, err := w.Write(transfer.EncodeLinks(links))
				return err
			}
			ctx, cancel := context.WithTimeout(c.ctx, callTimeout)
			defer cancel()
			data, err := c.cfg.Service.Export(ctx, ids)
			if err != nil {
				return err
			}
			if mime == mediatype.VCard {
				_, err = w.Write(data)
				return err
			}
			path, err := c.cfg.Files.Share(file, data)
			if err != nil {
				return err
			}
			return transfer.Files(path).Write(mime, w)
		},
	}
}

func (l *people) drag(rows []int) *widget.DragContent {
	var who []contactsapi.Summary
	for _, i := range rows {
		if e, ok := l.rows.At(i); ok {
			who = append(who, e.who...)
		}
	}
	if len(who) == 0 {
		return nil
	}
	for _, s := range who {
		l.c.dragged = append(l.c.dragged, s.ID)
	}
	return &widget.DragContent{Content: l.c.shared(who), OnDone: func(transfer.Action) { l.c.dragged = nil }}
}

func (c *Client) copy() {
	c.written(func(all []contactsapi.Person) {
		who := make([]contactsapi.Summary, len(all))
		for i, p := range all {
			who[i] = p.Summary
		}
		if err := c.cfg.Host.Copy(c.shared(who)); err != nil {
			c.failed(locale.T().Get("contacts-copy-failed"), err, c.copy)
			return
		}
		c.cfg.Host.Toast(locale.T().Get("contacts-copied"), nil)
	})
}

// copyLink puts the address of the person on the page on the clipboard.
func (c *Client) copyLink() {
	d := c.page.card()
	if d == nil {
		return
	}
	address := addressOf(d.person.ID)
	if err := c.cfg.Host.Copy(transfer.Text(address.String())); err != nil {
		c.failed(locale.T().Get("contacts-copy-failed"), err, c.copyLink)
		return
	}
	c.cfg.Host.Toast(locale.T().Get("contacts-copied"), nil)
}

// briefly is the cards of one person as one small enough for a code: what one
// would write on a card of paper.
func briefly(file []byte) (string, error) {
	cards, err := vcard.Read(file)
	if err != nil {
		return "", err
	}
	out := vcard.Card{Version: vcard.V3}
	for _, c := range cards {
		if out.FullName == "" {
			out.FullName, out.Name = c.DisplayName(), c.Name
		}
		out.Organization, out.Title = cmp.Or(out.Organization, c.Organization), cmp.Or(out.Title, c.Title)
		out.Emails, out.Phones, out.Links = added(out.Emails, c.Emails), added(out.Phones, c.Phones), added(out.Links, c.Links)
	}
	text, err := vcard.Encode(out)
	return string(text), err
}

func added(to, more []vcard.Field) []vcard.Field {
	for _, f := range more {
		if !slices.ContainsFunc(to, func(o vcard.Field) bool { return o.Value == f.Value }) {
			to = append(to, f)
		}
	}
	return to
}

// shareCode shows the person on the page as a code for the camera of a phone.
func (c *Client) shareCode() {
	d := c.page.card()
	if d == nil {
		return
	}
	person := d.person
	ask(c, func(ctx context.Context) (image.Image, error) {
		file, err := c.cfg.Service.Export(ctx, []contactsapi.CardID{person.ID})
		if err != nil {
			return nil, err
		}
		text, err := briefly(file)
		if err != nil {
			return nil, err
		}
		return qrcode.Encode(text, codeResolution)
	}, func(img image.Image, err error) {
		if err != nil {
			c.failed(locale.T().Get("contacts-code-failed"), err, c.shareCode)
			return
		}
		cfg, t := c.cfg, locale.T()
		code := widget.NewImage(img)
		code.SetAccessibleName(t.Get("contacts-code-of", i18n.Str("name", person.Name)))
		widgets.Pin(code, cfg.Px(codeSide), cfg.Px(codeSide))
		say := widget.NewLabel(cfg.Face(styling.Caption), t.Get("contacts-code-detail"), 0)
		say.SetWrap(true)
		say.AddClass(css.Caption, css.DimLabel)
		say.SetMaximumSize(cfg.Px(codeSide), 0)
		box := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceMD))
		box.AppendAligned(code, false, widget.AlignCenter)
		box.Append(say, false)
		if _, err := cfg.Host.Popover(app.PopoverConfig{Anchor: c.page.anchor(), Content: box, Align: app.PopoverEnd, Gap: widget.PopoverGap()}); err != nil {
			cfg.Log.Printf("contacts: show the code: %v", err)
		}
	})
}

func (c *Client) chooseImport() {
	c.cfg.Host.ChooseFiles(locale.T().Get("contacts-import"), c.ReadFiles)
}

// contactIn is the file of contacts that data is, or the one in the code that
// data is a picture of.
func contactIn(data []byte) ([]byte, error) {
	if _, picture := filemagic.Picture(data); !picture {
		return data, nil
	}
	img, err := render.DecodePreview(data, codeLook)
	if err != nil {
		return nil, err
	}
	whole := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(whole, whole.Bounds(), img, img.Bounds().Min, draw.Src)
	text, err := qrcode.Decode(whole)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", contactsapi.ErrNoContact, err)
	}
	return []byte(text), nil
}

// ReadFiles shows the contacts of files, or of the codes in pictures, before they
// are added anywhere.
func (c *Client) ReadFiles(paths []string) {
	type read struct {
		file     []byte
		contacts []contactsapi.Contact
	}
	ask(c, func(ctx context.Context) (read, error) {
		var out read
		for _, path := range paths {
			data, err := c.cfg.Files.Read(path)
			if err != nil {
				return out, err
			}
			if data, err = contactIn(data); err != nil {
				return out, fmt.Errorf("%s: %w", path, err)
			}
			out.file = append(append(out.file, data...), '\n')
		}
		var err error
		out.contacts, err = c.cfg.Service.Read(ctx, out.file)
		return out, err
	}, func(r read, err error) {
		switch {
		case errors.Is(err, contactsapi.ErrNoContact):
			c.cfg.Log.Printf("contacts: %v", err)
			c.cfg.Host.Toast(reason(err), nil)
		case err != nil:
			c.failed(locale.T().Get("contacts-file-failed"), err, func() { c.ReadFiles(paths) })
		default:
			c.page.preview(r.file, r.contacts)
		}
	})
}

// importFiles adds the contacts of files to an address book.
func (c *Client) importFiles(to contactsapi.BookID, paths []string) {
	ask(c, func(ctx context.Context) ([]contactsapi.Imported, error) {
		var out []contactsapi.Imported
		for _, path := range paths {
			data, err := c.cfg.Files.Read(path)
			if err != nil {
				return out, err
			}
			if data, err = contactIn(data); err != nil {
				return out, fmt.Errorf("%s: %w", path, err)
			}
			one, err := c.cfg.Service.Import(ctx, to, data)
			if err != nil {
				return out, err
			}
			out = append(out, one)
		}
		return out, nil
	}, func(all []contactsapi.Imported, err error) {
		c.imported(all)
		if err != nil {
			left := slices.Clone(paths[len(all):])
			c.failed(reason(err), err, func() { c.importFiles(to, left) })
		}
	})
}

func (c *Client) importData(to contactsapi.BookID, file []byte, then func()) {
	ask(c, func(ctx context.Context) (contactsapi.Imported, error) { return c.cfg.Service.Import(ctx, to, file) }, func(one contactsapi.Imported, err error) {
		if err != nil {
			c.failed(reason(err), err, func() { c.importData(to, file, then) })
			return
		}
		then()
		c.imported([]contactsapi.Imported{one})
	})
}

func (c *Client) imported(all []contactsapi.Imported) {
	if len(all) == 0 {
		return
	}
	var n int64
	undo := make([]contactsapi.Token, len(all))
	for i, one := range all {
		n, undo[i] = n+one.Contacts, one.Undo
	}
	c.changed(locale.T().Get("contacts-imported", i18n.Int("count", n)), undo...)
}
