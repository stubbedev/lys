package client_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/secrets/client"
)

type keyring map[string][]byte

func (k keyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	if attrs["server"] == "broken" {
		return nil, false, errors.New("bus down")
	}
	v, ok := k[attrs["server"]]
	return v, ok, nil
}

func TestPasswordReadsTheItemAndNamesWhatIsMissing(t *testing.T) {
	k := keyring{"mail.example": []byte("hunter2")}
	got, err := client.Password(context.Background(), k, map[string]string{"xdg:schema": "test.Password", "server": "mail.example"})
	if err != nil || string(got) != "hunter2" {
		t.Fatalf("a stored password: %q %v", got, err)
	}
	_, err = client.Password(context.Background(), k, map[string]string{"xdg:schema": "test.Password", "server": "dav.example"})
	if !errors.Is(err, client.ErrNoPassword) || !strings.Contains(err.Error(), "store one under server=dav.example xdg:schema=test.Password") {
		t.Fatalf("a missing password: %v", err)
	}
	if _, err := client.Password(context.Background(), k, map[string]string{"server": "broken"}); err == nil || errors.Is(err, client.ErrNoPassword) || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("a failing keyring: %v", err)
	}
}
