package app

import "github.com/stubbedev/lys/ui/internal/clipboard"

// Clipboard is the seat's regular and primary selections: ReadText and
// WriteText for ctrl+c/v content, ReadPrimary and WritePrimary for the
// middle-click selection, ReadImageBytes and WriteImage for pictures,
// and Write and Read for any transfer.Content (uri lists, HTML).
// It is the alias external consumers name the clipboard by. Every
// Application has the one its built-in copy and paste keys and text
// menu use (Application.Clipboard), which application code puts
// content on too - a launcher copying a calculator result, say. A
// compositor without a data device still yields one; its reads and
// writes then fail with ErrClipboardUnavailable. Reads
// take a callback: a peer may never answer, so the payload arrives on
// the loop goroutine when the transfer ends.
type Clipboard = clipboard.Clipboard

// ErrClipboardUnavailable reports that the clipboard holds no content
// in a usable type, or that the compositor offers no data device.
var ErrClipboardUnavailable = clipboard.ErrUnavailable
