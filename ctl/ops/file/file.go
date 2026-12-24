// Package file is the operations on files that the desktop has and a shell
// has not: the trash, the locations over a network or on a phone, the
// drives, and finding, opening and showing a file.
package file

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/vfs"
)

// Noun is `lysctl file`.
func Noun(c *dial.Connections) op.Noun { return noun(onDisk(c), onUDisks(c)) }

func noun(on op.Service[files], drives op.Service[drives]) op.Noun {
	on = op.Within(on, func(f files, limits op.Limits) files { return limited{files: f, limits: limits} })
	return op.Noun{
		Name:    "file",
		Area:    op.Apps,
		Summary: locale.Key("file-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				search(on), open(on), reveal(on),
				list(on), read(on), write(on), copyTo(on), moveTo(on),
				trash(on), listTrash(on), restore(on), emptyTrash(on),
				listDrives(drives), mount(drives), unmount(drives), eject(drives), watch(drives),
			}
		},
	}
}

// Location is a place on the disk, on a server or on a phone.
type Location string

// UnmarshalText reads a path, relative to the working directory or
// absolute, or the URL of a location elsewhere.
func (l *Location) UnmarshalText(text []byte) error {
	place := string(text)
	if !strings.Contains(place, "://") {
		if place == "" {
			return locale.Fail("file-error-no-location", locale.Str("value", strconv.Quote(place)))
		}
		path, err := filepath.Abs(place)
		if err != nil {
			return locale.Wrap(err, "file-error-find", locale.Str("value", strconv.Quote(place)))
		}
		place = path
	}
	at, err := vfs.Parse(place)
	if err != nil {
		return err
	}
	*l = Location(at.String())
	return nil
}

func passwordFlag(into *op.Secret) op.Param {
	return op.Flag("password", into, locale.Key("file-param-password"))
}

// Entry is something in a folder.
type Entry struct {
	Name     string    `json:"name"`
	Location string    `json:"location"`
	Folder   bool      `json:"folder"`
	Link     bool      `json:"link"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified,omitzero"`
}

func (e Entry) name() op.Value {
	if e.Folder {
		return op.Text(e.Name + "/").In(op.Active)
	}
	return op.Text(e.Name)
}

func (e Entry) size() op.Value {
	if e.Folder {
		return op.Value{Number: true}
	}
	return sizeValue(e.Size)
}

func sizeValue(size int64) op.Value { return op.Bytes(uint64(max(size, 0))) }

func timeValue(at time.Time) op.Value {
	if at.IsZero() {
		return op.Value{}
	}
	return op.Time(at.Local())
}

var entryFields = op.Fields[Entry]{
	{Label: "ctl-label-name", Value: Entry.name},
	{Label: "ctl-label-size", Value: Entry.size},
	{Label: "ctl-label-modified", Value: func(e Entry) op.Value { return timeValue(e.Modified) }},
}

type listParams struct {
	Location Location
	Password op.Secret
}

func list(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, listParams, []Entry]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("file-list"),
		Help:    locale.Key("file-list-help"),
		Examples: []op.Example{
			{Args: "sftp://ann@host/srv", Does: locale.Key("file-list-example-1")},
			{Args: "smb://host/share --password - < key", Does: locale.Key("file-list-example-2")},
		},
		WaitsForUser: true,
		Params: func(p *listParams) []op.Param {
			location := op.Arg("location", &p.Location, locale.Key("file-list-location"))
			location.Files = true
			return []op.Param{location, passwordFlag(&p.Password)}
		},
		Run: func(ctx context.Context, f files, p listParams) ([]Entry, error) {
			return f.List(ctx, string(p.Location), string(p.Password))
		},
		View: entryFields.Table(locale.Key("file-list-empty"), nil),
	})
}

// Existing is what to do with a name that is taken.
type Existing string

// The values of Existing.
const (
	KeepBoth Existing = "keep-both"
	Skip     Existing = "skip"
	Replace  Existing = "replace"
)

// Values lists them.
func (Existing) Values() []string {
	return []string{string(KeepBoth), string(Skip), string(Replace)}
}

// Transfer is files on their way into a folder.
type Transfer struct {
	Sources  []string
	To       string
	Existing Existing
	Password string
}

// Transferred is what became of a transfer.
type Transferred struct {
	To string `json:"to"`
	// Files are the sources that are there now, a folder with all in it.
	Files []string `json:"files"`
	// Skipped are the sources whose name was taken.
	Skipped []string `json:"skipped"`
}

func (t Transferred) answer() op.Document {
	return op.Answer(
		op.Message(locale.Say("file-transferred", locale.Int("count", len(t.Files)), locale.Str("to", t.To))),
		op.If(len(t.Skipped) > 0, op.Message(locale.Say("file-skipped", locale.Int("count", len(t.Skipped)))).In(op.Warn)),
	)
}

// landing is where the sources are in the folder they go to.
func (t Transfer) landing() []string {
	at := make([]string, len(t.Sources))
	for i, source := range t.Sources {
		at[i] = vfs.Join(t.To, vfs.Base(source))
	}
	return at
}

type transferParams struct {
	Sources  []Location
	To       Location
	Existing Existing
	Password op.Secret
}

func (p transferParams) transfer() Transfer {
	return Transfer{Sources: op.Strings(p.Sources), To: string(p.To), Existing: p.Existing, Password: string(p.Password)}
}

// transfer declares an operation that changes the files changed of a
// transfer, which may be elsewhere.
func transfer(on op.Service[files], verb string, summary, help locale.Key, changed func(Transfer) []string, do func(files, context.Context, Transfer) (Transferred, error)) op.Operation {
	return op.New(on, op.Spec[files, transferParams, Transferred]{
		Verb: verb, Effect: op.Destructive,
		Summary: summary,
		Help:    help,
		Examples: []op.Example{
			{Args: "report.pdf --to sftp://ann@host/srv", Does: locale.Key("file-transfer-example-1")},
			{Args: "'mtp://1-3/Internal storage/DCIM' --to ~/Pictures", Does: locale.Key("file-transfer-example-2")},
		},
		WaitsForUser: true,
		Params: func(p *transferParams) []op.Param {
			p.Existing = KeepBoth
			sources := op.Arg("file", &p.Sources, locale.Key("file-param-file-or-folder"))
			to := op.Flag("to", &p.To, locale.Key("file-transfer-to"))
			to.Required = true
			sources.Files, to.Files = true, true
			return []op.Param{
				sources, to,
				op.Flag("existing", &p.Existing, locale.Key("file-transfer-existing")),
				passwordFlag(&p.Password),
			}
		},
		Confirm: func(p transferParams) locale.Text {
			if p.Existing != Replace {
				return nil
			}
			return locale.Say("file-transfer-confirm", locale.Str("to", string(p.To)))
		},
		Files: func(_ context.Context, _ files, p *transferParams) (op.Files, error) {
			t := p.transfer()
			return op.Files{Reads: local(t.Sources), Changes: local(changed(t))}, nil
		},
		Run: func(ctx context.Context, f files, p transferParams) (Transferred, error) {
			return do(f, ctx, p.transfer())
		},
		View: Transferred.answer,
	})
}

func copyTo(on op.Service[files]) op.Operation {
	return transfer(on, "copy", "file-copy", "file-copy-help", Transfer.landing, files.Copy)
}

func moveTo(on op.Service[files]) op.Operation {
	return transfer(on, "move", "file-move", "file-move-help",
		func(t Transfer) []string { return append(t.landing(), t.Sources...) }, files.Move)
}
