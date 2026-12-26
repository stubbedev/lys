package openconnect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/xdg"
)

func TestAStoredSessionRoundTrips(t *testing.T) {
	s, ok := parseSession("authcookie=abc&user=alice\nvpn.example.com\npin-sha256:AAAA\n")
	if !ok {
		t.Fatal("a complete file does not parse")
	}
	if s != (session{cookie: "authcookie=abc&user=alice", host: "vpn.example.com", gwcert: "pin-sha256:AAAA"}) {
		t.Errorf("session = %+v", s)
	}
}

func TestATruncatedOrEmptyFileIsNoSessionRatherThanABrokenOne(t *testing.T) {
	// Handing a half-written cookie to the plugin fails at connect time
	// with no useful message; treating it as absent re-authenticates.
	for _, raw := range []string{"authcookie=abc\n", "\nvpn.example.com\npin-sha256:AAAA\n", ""} {
		if s, ok := parseSession(raw); ok {
			t.Errorf("parseSession(%q) = %+v", raw, s)
		}
	}
}

func TestASessionCachedBeforeCertificatePinningIsNotReused(t *testing.T) {
	// Two lines is the old shape: a secret set with no gwcert, which the
	// plugin rejects without ever starting.
	if s, ok := parseSession("authcookie=abc\nvpn.example.com\n"); ok {
		t.Errorf("session = %+v", s)
	}
}

func TestAUUIDThatCouldEscapeTheDirectoryIsRefused(t *testing.T) {
	c := testSigner(t).cache
	for _, uuid := range []string{"../../etc/passwd", "a/b", `a\b`, ""} {
		if path, ok := c.path(uuid, "cookie"); ok {
			t.Errorf("path(%q) = %q", uuid, path)
		}
	}
}

func TestARealUUIDLandsInsideTheStateDirectory(t *testing.T) {
	c := stateCache(envOf(map[string]string{xdg.StateHomeEnv: "/state"}))
	path, ok := c.path("6a1c-uuid", "cookie")
	if !ok || path != "/state/lys-shell/vpn/6a1c-uuid.cookie" {
		t.Errorf("path = %q, %v", path, ok)
	}
}

func TestTheStateDirectoryFallsBackToHomeForARelativeXDGStateHome(t *testing.T) {
	for _, state := range []string{"", "relative/state"} {
		c := stateCache(envOf(map[string]string{"HOME": "/home/ada", xdg.StateHomeEnv: state}))
		if c.dir != "/home/ada/.local/state/lys-shell/vpn" {
			t.Errorf(xdg.StateHomeEnv+"=%q: dir = %q", state, c.dir)
		}
	}
}

func TestWithNoStateDirectoryNothingIsCached(t *testing.T) {
	c := stateCache(envOf(map[string]string{}))
	c.storePassword("nowhere", "hunter2")
	if path, ok := c.path("nowhere", "password"); ok {
		t.Errorf("path = %q with no state directory", path)
	}
	if got, ok := c.password("nowhere"); ok {
		t.Errorf("password = %q with no state directory", got)
	}
}

func TestAStoredPasswordIsReplacedWholeAndNotRewrittenInPlace(t *testing.T) {
	c := testSigner(t).cache
	c.storePassword("p", "first")
	path, _ := c.path("p", "password")
	before := filepath.Join(t.TempDir(), "before")
	if err := os.Link(path, before); err != nil {
		t.Fatal(err)
	}
	c.storePassword("p", "second")
	old, err := os.ReadFile(before)
	if err != nil || string(old) != "first" {
		t.Errorf("the file that was replaced holds %q, %v; want it untouched", old, err)
	}
	if got, ok := c.password("p"); !ok || got != "second" {
		t.Errorf("password = %q, %v", got, ok)
	}
}

func TestCredentialsAreWrittenPrivateAndInTheirFormat(t *testing.T) {
	signer := testSigner(t)
	base := signer.cache.dir
	signer.cache.storeSession("fmt", session{cookie: "authcookie=abc", host: "vpn.example.com", gwcert: "pin-sha256:AAAA"})
	signer.cache.storePassword("fmt", "hunter2")

	dir := base
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode = %v, %v", info, err)
	}
	for file, want := range map[string]string{
		"fmt.cookie":   "authcookie=abc\nvpn.example.com\npin-sha256:AAAA\n",
		"fmt.password": "hunter2",
	} {
		path := filepath.Join(dir, file)
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != want {
			t.Errorf("%s = %q, %v; want %q", file, raw, err, want)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v, want 0600", file, info.Mode().Perm())
		}
	}
	// A password file with a trailing newline (written by hand) reads
	// without it.
	if err := os.WriteFile(filepath.Join(dir, "fmt.password"), []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := signer.cache.password("fmt"); got != "hunter2" {
		t.Errorf("password = %q", got)
	}
}

func TestForgettingAProfileRemovesBothFilesFromDisk(t *testing.T) {
	// Deleting a VPN used to leave its session cookie and its password
	// behind, under a UUID nothing would ever look up again.
	signer := testSigner(t)
	const uuid = "cache-round-trip"
	stored := session{cookie: "authcookie=abc", host: "vpn.example.com", gwcert: "pin-sha256:AAAA"}
	signer.cache.storeSession(uuid, stored)
	signer.cache.storePassword(uuid, "hunter2")
	if got, ok := signer.cache.session(uuid); !ok || got != stored {
		t.Fatalf("session = %+v, %v", got, ok)
	}
	if got, ok := signer.cache.password(uuid); !ok || got != "hunter2" {
		t.Fatalf("password = %q, %v", got, ok)
	}

	signer.handOut(uuid, stored)
	signer.Forget(uuid)
	if _, ok := signer.cache.session(uuid); ok {
		t.Error("the session survived")
	}
	if _, ok := signer.cache.password(uuid); ok {
		t.Error("the password survived")
	}
	for _, ext := range []string{"cookie", "password"} {
		path, _ := signer.cache.path(uuid, ext)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("the %s file survived: %v", ext, err)
		}
	}
	if _, handed := signer.handed.lastOf(uuid); handed {
		t.Error("the handed-out record survived")
	}
}

func TestTheTestHelpersGoThroughTheSameCache(t *testing.T) {
	signer := testSigner(t)
	if _, ok := signer.RememberedPassword("helper"); ok {
		t.Fatal("a password before one was remembered")
	}
	signer.RememberPassword("helper", "hunter2")
	if got, ok := signer.cache.password("helper"); !ok || got != "hunter2" {
		t.Errorf("cached = %q, %v", got, ok)
	}
	if got, ok := signer.RememberedPassword("helper"); !ok || got != "hunter2" {
		t.Errorf("remembered = %q, %v", got, ok)
	}
}

func envOf(vars map[string]string) xdg.Env {
	return func(name string) string { return vars[name] }
}

func TestTheBrowserFormsGoToTheEnvironmentsTemporaryDirectory(t *testing.T) {
	if got := tempDirOf(envOf(map[string]string{"TMPDIR": "/run/user/1000/tmp"})); got != "/run/user/1000/tmp" {
		t.Errorf("TMPDIR set: %q", got)
	}
	if got := tempDirOf(envOf(map[string]string{})); got != "/tmp" {
		t.Errorf("TMPDIR unset: %q, want /tmp", got)
	}
}
