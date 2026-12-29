package mime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/mediatype"
)

// programs are the types of files that run, or say what does, as they are
// opened.
var programs = []string{
	mediatype.Executable, mediatype.DesktopEntry, "application/vnd.microsoft.portable-executable", "application/x-ms-dos-executable", "application/x-msdownload",
	"application/x-msi", "application/x-ms-shortcut", "application/x-java-archive", mediatype.JavaArchive, "application/x-java-jnlp-file",
	"application/vnd.appimage", "application/x-iso9660-appimage", "application/x-sharedlib",
}

// IsProgram reports a file that is a program, by its permissions or what it
// holds, or that starts one, as a .desktop file does.
func (db *Database) IsProgram(path string) (bool, error) {
	st, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if strings.EqualFold(filepath.Ext(path), ".desktop") || st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
		return true, nil
	}
	kind, err := db.TypeOfFile(path)
	return slices.ContainsFunc(programs, func(program string) bool { return db.IsA(kind, program) }), err
}
