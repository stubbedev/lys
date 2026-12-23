// Package netfs connects to a network location by its scheme: SFTP,
// WebDAV, FTP and FTPS, or SMB, each through its own vfs client.
package netfs

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/davfs"
	"github.com/stubbedev/lys/desktop/vfs/ftpfs"
	"github.com/stubbedev/lys/desktop/vfs/sftpfs"
	"github.com/stubbedev/lys/desktop/vfs/smbfs"
)

// Options are what a connection reaches beyond its credentials: the
// SSH agent's socket an SFTP login tries first, "" for none.
type Options struct {
	AgentSocket string
}

// Connect connects to the server of loc with a; the errors are the
// clients' own, typed by vfs.
func Connect(ctx context.Context, loc vfs.Location, a vfs.Access, o Options) (vfs.Conn, error) {
	srv := loc.Server
	switch srv.Scheme {
	case vfs.SFTP:
		return sftpfs.Dial(ctx, srv, a, sftpfs.Options{AgentSocket: o.AgentSocket})
	case vfs.DAV, vfs.DAVS:
		return davfs.Dial(ctx, srv, a, loc.Path)
	case vfs.FTP, vfs.FTPS:
		return ftpfs.Dial(ctx, srv, a)
	case vfs.SMB:
		return smbfs.Dial(ctx, srv, a.Credentials)
	}
	return nil, fmt.Errorf("connect to %s: no client for %q: %w", srv, srv.Scheme, vfs.ErrUnsupported)
}

// SystemTrust is the trust of the user with home: the hosts ssh knows.
func SystemTrust(home string) *vfs.Trust {
	return &vfs.Trust{KnownHosts: filepath.Join(home, ".ssh", "known_hosts")}
}

// NeedsDomain reports a scheme whose login names a domain too.
func NeedsDomain(s vfs.Scheme) bool { return s == vfs.SMB }
