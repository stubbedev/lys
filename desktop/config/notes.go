package config

// NotesConfig is the notes section: where lys-notes keeps the notes.
//
// The Notes application.
type NotesConfig struct {
	// Folder the notes are in, as a whole path or one that starts with `~/`. It
	// has to be there. Empty for `$XDG_DATA_HOME/lys-shell/notes`. A change here
	// leaves the notes where they are; Settings can move them along.
	Folder string `cfg:"folder"`
}
