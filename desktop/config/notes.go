package config

// NotesConfig is the notes section: where lys-notes keeps the notes.
//
// The Notes application.
type NotesConfig struct {
	// Folder of the notes: a whole path, or one from `~/`, that exists.
	// Empty for `$XDG_DATA_HOME/lys-shell/notes`. A change here moves no
	// notes; Settings can move them along.
	Folder string `cfg:"folder"`
}
