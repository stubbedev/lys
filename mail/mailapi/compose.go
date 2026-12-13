package mailapi

import (
	"context"
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const ErrNoFolder = Interface + ".Error.NoFolder"

type Identity struct {
	Account   string
	Name      string
	Address   string
	Signature string
}

type Part struct {
	Message int64
	Part    string
}

type File struct {
	Name string
	Type string
	Data dbus.UnixFD
}

type Draft struct {
	Account  string
	From     string
	To       []Address
	Cc       []Address
	Bcc      []Address
	Subject  string
	Text     string
	Reply    int64
	Replaces int64
	Parts    []Part
	Files    []File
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
