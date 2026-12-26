package openconnect

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
)

// The per-profile credential cache for the openconnect family.
//
// Two things are kept, both keyed by NM profile UUID:
//
//   - the session cookie, so a reconnect after a dropped tunnel or a
//     resume from suspend does not mean another 2FA prompt;
//   - the password, so the only thing a routine connect asks for is the
//     second factor.
//
// Neither belongs in NetworkManager's store: they are lys-shell's own
// artifacts in a shape no other NM client can interpret. They live in
// $XDG_STATE_HOME/lys-shell/vpn as <uuid>.cookie (three lines: cookie,
// host, gwcert) and <uuid>.password (the password as typed), plain
// text. The directory is created 0700 and the files written
// 0600 through the open mode rather than a chmod afterwards, so there is
// no window in which a session cookie is world-readable.

// cache is the credential cache in dir; the zero cache, with no
// directory, keeps nothing.
type cache struct{ dir string }

// stateCache is the cache in env's $XDG_STATE_HOME/lys-shell/vpn, or the
// default state directory under $HOME; none when env has neither.
func stateCache(env xdg.Env) cache {
	dir, ok := env.StateDir(identity.Name)
	if !ok {
		return cache{}
	}
	return cache{dir: filepath.Join(dir, "vpn")}
}

// path is where one of a profile's files lives. A UUID is the only
// thing that reaches this, but it arrives from NM's dictionary rather
// than from a type that guarantees its shape, and a stray separator
// would write outside the state directory.
func (c cache) path(uuid, extension string) (string, bool) {
	if c.dir == "" || uuid == "" || strings.ContainsAny(uuid, `/\`) || strings.Contains(uuid, "..") {
		return "", false
	}
	return filepath.Join(c.dir, uuid+"."+extension), true
}

func (c cache) writePrivate(uuid, extension, contents string) {
	path, ok := c.path(uuid, extension)
	if !ok {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		log.Printf("vpn: cannot create the VPN credential directory: %v", err)
		return
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // cache.path refuses anything that could leave the state directory
	if err == nil {
		_, err = file.WriteString(contents)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		log.Printf("vpn: cannot write VPN credentials: %v", err)
	}
}

func (c cache) read(uuid, extension string) (string, bool) {
	path, ok := c.path(uuid, extension)
	if !ok {
		return "", false
	}
	raw, err := os.ReadFile(path) //nolint:gosec // cache.path refuses anything that could leave the state directory
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func (c cache) remove(uuid, extension string) {
	path, ok := c.path(uuid, extension)
	if !ok {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("vpn: cannot forget VPN credentials: %v", err)
	}
}

// session is the cached session for a profile, if one was stored.
func (c cache) session(uuid string) (session, bool) {
	raw, ok := c.read(uuid, "cookie")
	if !ok {
		return session{}, false
	}
	return parseSession(raw)
}

// storeSession caches a session for reuse on the next connect.
func (c cache) storeSession(uuid string, s session) {
	c.writePrivate(uuid, "cookie", s.cookie+"\n"+s.host+"\n"+s.gwcert+"\n")
}

// forgetSession drops a cached session — the gateway rejected it, or
// the user asked for a fresh sign-in.
func (c cache) forgetSession(uuid string) { c.remove(uuid, "cookie") }

// password is the cached password for a profile.
func (c cache) password(uuid string) (string, bool) {
	raw, ok := c.read(uuid, "password")
	if !ok {
		return "", false
	}
	return strings.TrimRight(raw, "\n"), true
}

// storePassword stores a password that authenticated successfully.
func (c cache) storePassword(uuid, password string) { c.writePrivate(uuid, "password", password) }

// forgetPassword drops a stored password the gateway refused.
func (c cache) forgetPassword(uuid string) { c.remove(uuid, "password") }

// parseSession reads the three-line cookie file back. A file written
// before the certificate pin was part of a session has two lines, and
// reads as no session at all: the plugin refuses a secret set without a
// gwcert, so reusing one would fail the activation with nothing to show
// for it.
func parseSession(raw string) (session, bool) {
	lines := strings.SplitN(raw, "\n", 4)
	if len(lines) < 3 {
		return session{}, false
	}
	line := func(i int) string { return strings.TrimSpace(strings.TrimSuffix(lines[i], "\r")) }
	s := session{cookie: line(0), host: line(1), gwcert: line(2)}
	if s.cookie == "" || s.host == "" || s.gwcert == "" {
		return session{}, false
	}
	return s, true
}
