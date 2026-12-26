package x11

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testCookie = "0123456789abcdef"

func authEntry(family uint16, fields ...string) []byte {
	entry := binary.BigEndian.AppendUint16(nil, family)
	for _, f := range fields {
		entry = binary.BigEndian.AppendUint16(entry, uint16(len(f)))
		entry = append(entry, f...)
	}
	return entry
}

func authorityEnv(path string) func(string) string {
	return func(name string) string {
		if name == "XAUTHORITY" {
			return path
		}
		return ""
	}
}

// The cookie is the one of the display. A file that is not there, or names
// other displays, has none; one that does not read, or is cut short before it
// names the display, says so.
func TestTheCookieIsTheDisplays(t *testing.T) {
	const wild = 65535
	entry := authEntry(wild, "", "7", authProtocol, testCookie)
	other := authEntry(wild, "", "3", authProtocol, "another")
	for name, c := range map[string]struct {
		file []byte
		want string
		err  error
	}{
		"the display's":     {append(append([]byte{}, other...), entry...), testCookie, nil},
		"another display's": {other, "", nil},
		"empty":             {[]byte{}, "", nil},
		"no file":           {nil, "", nil},
		"cut in an entry":   {append(append([]byte{}, other...), entry[:len(entry)-1]...), "", errCutShort},
		"cut in a family":   {append(append([]byte{}, other...), 1), "", errCutShort},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "authority")
			if c.file != nil {
				if err := os.WriteFile(path, c.file, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, cookie, err := authCookie("7", authorityEnv(path))
			if string(cookie) != c.want || !errors.Is(err, c.err) {
				t.Errorf("cookie %q, %v; want %q, %v", cookie, err, c.want, c.err)
			}
		})
	}
	if _, _, err := authCookie("7", authorityEnv(t.TempDir())); err == nil || !strings.Contains(err.Error(), "the cookie of display 7") {
		t.Errorf("an authority file that is a directory: %v, want why it was not read", err)
	}
}

func answerSetup(t *testing.T, server net.Conn, accepted byte, reason string) {
	t.Helper()
	request := make([]byte, 12)
	if _, err := server.Read(request); err != nil {
		t.Error(err)
	}
	head := []byte{accepted, byte(len(reason)), 11, 0, 0, 0, 0, 0}
	binary.LittleEndian.PutUint16(head[6:], uint16((len(reason)+pad4(len(reason)))/4))
	if _, err := server.Write(append(append(head, reason...), make([]byte, pad4(len(reason)))...)); err != nil {
		t.Error(err)
	}
}

// A server that lets the user in without a cookie is connected to however the
// authority file reads; one that refuses is told of with why there was none.
func TestARefusalSaysWhyThereWasNoCookie(t *testing.T) {
	unreadable := authorityEnv(t.TempDir())
	setup := func(accepted byte, reason string) error {
		client, server := net.Pipe()
		defer client.Close()
		defer server.Close()
		done := make(chan struct{})
		go func() {
			defer close(done)
			answerSetup(t, server, accepted, reason)
		}()
		err := (&Conn{conn: client}).setup("7", unreadable)
		<-done
		return err
	}
	if err := setup(1, ""); err != nil {
		t.Errorf("an accepted connection: %v", err)
	}
	err := setup(0, "No protocol specified")
	if _, ok := errors.AsType[*fs.PathError](err); !ok || !strings.Contains(err.Error(), "refused: No protocol specified") {
		t.Errorf("a refused connection: %v, want the refusal and why the cookie was not read", err)
	}
}
