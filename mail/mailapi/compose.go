package mailapi

import (
	"context"
	"fmt"
	"os"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	MaxFiles = 100
	MaxParts = 100
)

// MaxSubject is the longest subject, in characters, and MaxRecipients
// the most people, that a message is written with.
const (
	MaxSubject    = 998
	MaxRecipients = 100
)

// SignatureMark is the line a signature begins below, whose space at the end
// does not say that the next line goes on with it (RFC 3676 section 4.3).
const SignatureMark = "-- "

// CallTimeout is how long lys-mail works on a call before it gives up,
// and so how long its client waits; SendTimeout is the same for a call
// that carries a message's attachments.
const (
	CallTimeout = 2 * time.Minute
	SendTimeout = 10 * time.Minute
)

type Identity struct {
	Account   string `json:"account"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Signature string `json:"signature"`
}

// Part is a part of a stored message a draft carries: attached as a
// file, or, under a ContentID, a picture its HTML shows by that id.
type Part struct {
	Message   int64  `json:"message"`
	Part      string `json:"part"`
	ContentID string `json:"content_id"`
}

// File is a file handed over the bus: its name, its media type and a
// descriptor it is read from once.
type File struct {
	Name string      `json:"name"`
	Type string      `json:"type"`
	Data dbus.UnixFD `json:"-"`
}

// DraftFile is a file a draft carries: attached, or, under a
// ContentID, a picture its HTML shows by that id.
type DraftFile struct {
	File
	ContentID string `json:"content_id"`
}

type Draft struct {
	Account  string      `json:"account"`
	From     string      `json:"from"`
	To       []Address   `json:"to"`
	Cc       []Address   `json:"cc"`
	Bcc      []Address   `json:"bcc"`
	Subject  string      `json:"subject"`
	Text     string      `json:"text"`
	HTML     string      `json:"html"`
	Reply    int64       `json:"reply"`
	Replaces int64       `json:"replaces"`
	Parts    []Part      `json:"parts"`
	Files    []DraftFile `json:"files"`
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
	ID       int64    `json:"id"`
	Parts    []Part   `json:"parts"`
	Problems []string `json:"problems"`
}

type Resumed struct {
	Draft       Draft        `json:"draft"`
	Attachments []Attachment `json:"attachments"`
}

func (c Client) Identities(ctx context.Context) ([]Identity, error) {
	return ask[[]Identity](ctx, c, "list the identities", "Identities")
}

func (c Client) Body(ctx context.Context, id int64) (Body, error) {
	return ask[Body](ctx, c, fmt.Sprintf("the body of message %d", id), "Body", id)
}

func (c Client) Send(ctx context.Context, d Draft) ([]string, error) {
	return ask[[]string](ctx, c, "send from "+d.From, "Send", d)
}

func (c Client) SaveDraft(ctx context.Context, d Draft) (Saved, error) {
	var out Saved
	if err := c.remote.Call(ctx, "SaveDraft", []any{&out.ID, &out.Parts, &out.Problems}, d); err != nil {
		return Saved{}, fmt.Errorf("save a draft from %s: %w", d.From, err)
	}
	return out, nil
}

func (c Client) Draft(ctx context.Context, id int64) (Resumed, error) {
	var out Resumed
	if err := c.remote.Call(ctx, "Draft", []any{&out.Draft, &out.Attachments}, id); err != nil {
		return Resumed{}, fmt.Errorf("draft %d: %w", id, err)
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
