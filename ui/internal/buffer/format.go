// The one shm pixel format lys-ui submits: the constant every buffer
// the session arena hands out is created with, and the diagnostics
// line the doctor block reports. It lives here so the doctor quotes
// the wire truth instead of restating it.
package buffer

import "strconv"

// FormatName describes the shm pixel format every lys-ui buffer uses:
// ARGB8888 premultiplied, byte order B, G, R, A - the format
// wl_shm.format advertises as Format and the only one the session
// requires (see wlsession.Connect).
func FormatName() string {
	return "ARGB8888 premultiplied (wl_shm format 0x" + strconv.FormatUint(uint64(Format), 16) + ")"
}
