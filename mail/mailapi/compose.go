package mailapi

import (
	"context"
	"fmt"
	"os"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	MaxFiles = 100
	MaxParts = 100
)

type Identity struct {
	Account   string
	Name      string
	Address   string
	Signature string
}

// Part is a part of a stored message a draft carries: attached as a
// file, or, under a ContentID, a picture its HTML shows by that id.
type Part struct {
	Message   int64
	Part      string
	ContentID string
}

// File is a file handed over the bus: its name, its media type and a
// descriptor it is read from once.
type File struct {
	Name string
	Type string
	Data dbus.UnixFD
}

// DraftFile is a file a draft carries: attached, or, under a
// ContentID, a picture its HTML shows by that id.
type DraftFile struct {
	File
	ContentID string
}

type Draft struct {
	Account  string
	From     string
	To       []Address
	Cc       []Address
	Bcc      []Address
	Subject  string
	Text     string
	HTML     string
	Reply    int64
	Replaces int64
	Parts    []Part
	Files    []DraftFile
}

// Handed are the files d carries, as the bus hands them over.
func (d Draft) Handed() []File {
	out := make([]File, len(d.Files))
	for i, f := range d.Files {
		out[i] = f.File
	}
	return out
}

type Saved struct {
	ID       int64
	Parts    []Part
	Problems []string
}

type Resumed struct {
	Draft       Draft
	Attachments []Attachment
}

func (c Client) Identities(ctx context.Context) ([]Identity, error) {
	var out []Identity
	if err := c.obj.CallWithContext(ctx, Interface+".Identities", 0).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: list the identities: %w", BusName, err)
	}
	return out, nil
}

func (c Client) Body(ctx context.Context, id int64) (Body, error) {
	var out Body
	if err := c.obj.CallWithContext(ctx, Interface+".Body", 0, id).Store(&out); err != nil {
		return Body{}, fmt.Errorf("%s: the body of message %d: %w", BusName, id, err)
	}
	return out, nil
}

func (c Client) Send(ctx context.Context, d Draft) ([]string, error) {
	var problems []string
	if err := c.obj.CallWithContext(ctx, Interface+".Send", 0, d).Store(&problems); err != nil {
		return nil, fmt.Errorf("%s: send from %s: %w", BusName, d.From, err)
	}
	return problems, nil
}

func (c Client) SaveDraft(ctx context.Context, d Draft) (Saved, error) {
	var out Saved
	if err := c.obj.CallWithContext(ctx, Interface+".SaveDraft", 0, d).Store(&out.ID, &out.Parts, &out.Problems); err != nil {
		return Saved{}, fmt.Errorf("%s: save a draft from %s: %w", BusName, d.From, err)
	}
	return out, nil
}

func (c Client) Draft(ctx context.Context, id int64) (Resumed, error) {
	var out Resumed
	if err := c.obj.CallWithContext(ctx, Interface+".Draft", 0, id).Store(&out.Draft, &out.Attachments); err != nil {
		return Resumed{}, fmt.Errorf("%s: draft %d: %w", BusName, id, err)
	}
	return out, nil
}

type Received []*os.File

func Receive(files []File) (Received, error) {
	out := make(Received, 0, len(files))
	var bad []string
	for _, f := range files {
		if f.Data < 0 {
			bad = append(bad, f.Name)
			continue
		}
		out = append(out, os.NewFile(uintptr(f.Data), f.Name))
	}
	if len(bad) > 0 {
		out.Close()
		return nil, fmt.Errorf("the files %q came without a descriptor", bad)
	}
	return out, nil
}

func (r Received) Close() {
	for _, f := range r {
		_ = f.Close()
	}
}
