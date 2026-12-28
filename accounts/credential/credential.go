// Package credential keeps the passwords of the accounts in the Secret
// Service: one an account, and one more for a service that has its own.
package credential

import (
	"context"
	"fmt"
	"maps"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/secrets/client"
)

const (
	Schema = "dev.stubbe.lys.Accounts.Password"
	// MailSchema is what the passwords are under that Mail's settings or its
	// user stored for each protocol, before one was the account's.
	MailSchema = "dev.stubbe.lys.Mail.Password"
)

const (
	accountAttribute  = "account"
	protocolAttribute = "protocol"
	serviceAttribute  = "service"

	everyService accountsapi.Service = "all"
)

// Keyring keeps secrets by their attributes. As in the Secret Service, an item
// is found by any of its attributes, and stored over one of the same ones.
type Keyring interface {
	Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error)
	Store(ctx context.Context, label string, attrs map[string]string, value []byte) error
	Delete(ctx context.Context, attrs map[string]string) error
}

// Attributes are what an item of schema about an account is found by, with
// more of them given.
func Attributes(schema string, id accountsapi.ID, more map[string]string) map[string]string {
	attrs := map[string]string{client.SchemaAttribute: schema, accountAttribute: string(id)}
	maps.Copy(attrs, more)
	return attrs
}

// OfService are the attributes of the password s has of its own.
func OfService(id accountsapi.ID, s accountsapi.Service) map[string]string {
	return Attributes(Schema, id, map[string]string{serviceAttribute: string(s)})
}

// OfAccount are the attributes of the password for every service without its
// own.
func OfAccount(id accountsapi.ID) map[string]string { return OfService(id, everyService) }

// OfMail are the attributes of a password kept for one of Mail's protocols.
func OfMail(id accountsapi.ID, p accountsapi.Protocol) map[string]string {
	return Attributes(MailSchema, id, map[string]string{protocolAttribute: string(p)})
}

var mailProtocols = [...]accountsapi.Protocol{accountsapi.IMAP, accountsapi.SMTP}

// Password is what the account logs in to a server of p with: the narrowest
// one that is stored.
func Password(ctx context.Context, k Keyring, id accountsapi.ID, p accountsapi.Protocol) ([]byte, error) {
	kept := []map[string]string{OfService(id, p.Service()), OfAccount(id)}
	if p.Service() == accountsapi.ServiceMail {
		kept = append([]map[string]string{OfMail(id, p)}, kept...)
	}
	for _, attrs := range kept {
		value, found, err := k.Lookup(ctx, attrs)
		if err != nil {
			return nil, fmt.Errorf("account %s: read the %s password: %w", id, p, err)
		}
		if found {
			return value, nil
		}
	}
	return nil, accountsapi.ErrNoPassword.Errorf("account %s: no %s password in the Secret Service", id, p)
}

// SetPassword stores the account's password, or the one own has for itself.
// Either is what Mail logs in with from then on, so what was kept for its
// protocols goes.
func SetPassword(ctx context.Context, k Keyring, id accountsapi.ID, own accountsapi.Service, value []byte) error {
	attrs, label := OfAccount(id), fmt.Sprintf("lys account %s", id)
	if own != "" {
		attrs, label = OfService(id, own), fmt.Sprintf("lys account %s, %s", id, own)
	}
	if err := k.Store(ctx, label, attrs, value); err != nil {
		return fmt.Errorf("account %s: store the password: %w", id, err)
	}
	if own != "" && own != accountsapi.ServiceMail {
		return nil
	}
	return forgetMail(ctx, k, id)
}

func forgetMail(ctx context.Context, k Keyring, id accountsapi.ID) error {
	for _, p := range mailProtocols {
		if err := k.Delete(ctx, OfMail(id, p)); err != nil {
			return fmt.Errorf("account %s: forget the %s password: %w", id, p, err)
		}
	}
	return nil
}

// ForgetPasswords deletes every password of the account.
func ForgetPasswords(ctx context.Context, k Keyring, id accountsapi.ID) error {
	if err := k.Delete(ctx, Attributes(Schema, id, nil)); err != nil {
		return fmt.Errorf("account %s: forget the passwords: %w", id, err)
	}
	return forgetMail(ctx, k, id)
}
