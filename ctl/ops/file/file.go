// Package file is the operations on files that the desktop has and a shell
// has not: the trash, the locations over a network or on a phone, the
// drives, and finding, opening and showing a file.
package file

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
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
		Summary: "The trash, drives, network locations, and finding files",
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

const locationHelp = "A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere."

// UnmarshalText reads a path, relative to the working directory or
// absolute, or the URL of a location elsewhere.
func (l *Location) UnmarshalText(text []byte) error {
	place := string(text)
	if !strings.Contains(place, "://") {
		if place == "" {
			return fmt.Errorf("%q is no location", place)
		}
		path, err := filepath.Abs(place)
		if err != nil {
			return fmt.Errorf("find %q: %w", place, err)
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
	return op.Flag("password", into, "The password for the server, instead of the one the file manager kept")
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
	{Label: "Name", Value: Entry.name},
	{Label: "Size", Value: Entry.size},
	{Label: "Modified", Value: func(e Entry) op.Value { return timeValue(e.Modified) }},
}

type listParams struct {
	Location Location
	Password op.Secret
}

func list(on op.Service[files]) op.Operation {
	return op.New(on, op.Spec[files, listParams, []Entry]{
		Verb: "list", Effect: op.Read,
		Summary: "List a folder, on a server or a phone too",
		Help:    "ls does the same for a folder on this computer. " + locationHelp,
		Examples: []op.Example{
			{Args: "sftp://ann@host/srv", Does: "list a folder on a server"},
			{Args: "smb://host/share --password - < key", Does: "log in with the password in a file"},
		},
		WaitsForUser: true,
		Params: func(p *listParams) []op.Param {
			location := op.Arg("location", &p.Location, "The folder to list")
			location.Files = true
			return []op.Param{location, passwordFlag(&p.Password)}
		},
		Run: func(ctx context.Context, f files, p listParams) ([]Entry, error) {
			return f.List(ctx, string(p.Location), string(p.Password))
		},
		View: entryFields.Table("The folder is empty.", nil),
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

func fileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

func (t Transferred) answer() op.Document {
	return op.Answer(op.Text(fileCount(len(t.Files))+" to "+t.To), op.If(len(t.Skipped) > 0, op.Text(fmt.Sprintf("%d skipped", len(t.Skipped))).In(op.Warn)))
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
func transfer(on op.Service[files], verb, summary, help string, changed func(Transfer) []string, do func(files, context.Context, Transfer) (Transferred, error)) op.Operation {
	return op.New(on, op.Spec[files, transferParams, Transferred]{
		Verb: verb, Effect: op.Destructive,
		Summary: summary,
		Help:    help + " " + locationHelp,
		Examples: []op.Example{
			{Args: "report.pdf --to sftp://ann@host/srv", Does: "send a file to a server"},
			{Args: "'mtp://1-3/Internal storage/DCIM' --to ~/Pictures", Does: "fetch the pictures of a phone"},
		},
		WaitsForUser: true,
		Params: func(p *transferParams) []op.Param {
			p.Existing = KeepBoth
			sources := op.Arg("file", &p.Sources, "A file or a folder")
			to := op.Flag("to", &p.To, "The folder to put them in")
			to.Required = true
			sources.Files, to.Files = true, true
			return []op.Param{
				sources, to,
				op.Flag("existing", &p.Existing, "What to do when a name is taken"),
				passwordFlag(&p.Password),
			}
		},
		Confirm: func(p transferParams) string {
			if p.Existing != Replace {
				return ""
			}
			return fmt.Sprintf("Replace what has the same name in %s?", p.To)
		},
		Files: func(_ context.Context, _ files, p transferParams) (op.Files, error) {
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
	return transfer(on, "copy", "Copy files to or from a server, a phone or a drive",
		"cp does the same between two folders of this computer. Nothing that is there is written over unless what exists is to be replaced.", Transfer.landing, files.Copy)
}

func moveTo(on op.Service[files]) op.Operation {
	return transfer(on, "move", "Move files to or from a server, a phone or a drive",
		"mv does the same between two folders of this computer. What cannot be renamed is copied whole before the original is removed. Nothing that is there is written over unless what exists is to be replaced.",
		func(t Transfer) []string { return append(t.landing(), t.Sources...) }, files.Move)
}
