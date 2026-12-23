// Package fileindextest builds file index snapshots for tests.
package fileindextest

import "github.com/stubbedev/lys/shell/service/fileindex"

// Folders are the folders of files, those of one folder next to each
// other.
func Folders(files ...fileindex.File) []*fileindex.Folder {
	var out []*fileindex.Folder
	for i := 0; i < len(files); {
		at := i
		var children []fileindex.Child
		for ; i < len(files) && files[i].Folder == files[at].Folder; i++ {
			children = append(children, files[i].Child)
		}
		out = append(out, &fileindex.Folder{Path: files[at].Folder, Names: fileindex.NamesOf(children...)})
	}
	return out
}
