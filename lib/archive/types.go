package archive

import (
	"slices"
	"strings"
)

// archiveType is a shared-mime-info type of an archive lys reads: the kind
// it names, and whether it is a document or package of its own, which an
// app of its own opens rather than an archiver.
type archiveType struct {
	name   string
	kind   Kind
	ownApp bool
}

// archiveTypes are the archive types lys reads, sorted by type for
// typeEntry's binary search. A type is a hint for what a file holds;
// [Open] tells by the content.
var archiveTypes = [...]archiveType{
	{name: "application/epub+zip", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/gzip", kind: Kind{Format: Stream, Codec: Gzip}},
	{name: "application/java-archive", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/vnd.android.package-archive", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/vnd.comicbook+zip", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/vnd.comicbook-rar", kind: Kind{Format: Rar}, ownApp: true},
	{name: "application/vnd.debian.binary-package", kind: Kind{Format: Ar}, ownApp: true},
	{name: "application/vnd.efi.iso", kind: Kind{Format: ISO}, ownApp: true},
	{name: "application/vnd.rar", kind: Kind{Format: Rar}},
	{name: "application/x-7z-compressed", kind: Kind{Format: SevenZip}},
	{name: "application/x-archive", kind: Kind{Format: Ar}},
	{name: "application/x-brotli", kind: Kind{Format: Stream, Codec: Brotli}},
	{name: "application/x-brotli-compressed-tar", kind: Kind{Format: Tar, Codec: Brotli}},
	{name: "application/x-bzip", kind: Kind{Format: Stream, Codec: Bzip2}},
	{name: "application/x-bzip-compressed-tar", kind: Kind{Format: Tar, Codec: Bzip2}},
	{name: "application/x-bzip2", kind: Kind{Format: Stream, Codec: Bzip2}},
	{name: "application/x-bzip2-compressed-tar", kind: Kind{Format: Tar, Codec: Bzip2}},
	{name: "application/x-cd-image", kind: Kind{Format: ISO}, ownApp: true},
	{name: "application/x-compress", kind: Kind{Format: Stream, Codec: Compress}},
	{name: "application/x-compressed-tar", kind: Kind{Format: Tar, Codec: Gzip}},
	{name: "application/x-cpio", kind: Kind{Format: Cpio}},
	{name: "application/x-cpio-compressed", kind: Kind{Format: Cpio, Codec: Gzip}},
	{name: "application/x-lz4", kind: Kind{Format: Stream, Codec: Lz4}},
	{name: "application/x-lz4-compressed-tar", kind: Kind{Format: Tar, Codec: Lz4}},
	{name: "application/x-lzip", kind: Kind{Format: Stream, Codec: Lzip}},
	{name: "application/x-lzip-compressed-tar", kind: Kind{Format: Tar, Codec: Lzip}},
	{name: "application/x-lzma", kind: Kind{Format: Stream, Codec: Lzma}},
	{name: "application/x-lzma-compressed-tar", kind: Kind{Format: Tar, Codec: Lzma}},
	{name: "application/x-rpm", kind: Kind{Format: Rpm}, ownApp: true},
	{name: "application/x-tar", kind: Kind{Format: Tar}},
	{name: "application/x-tarz", kind: Kind{Format: Tar, Codec: Compress}},
	{name: "application/x-wheel+zip", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/x-xpinstall", kind: Kind{Format: Zip}, ownApp: true},
	{name: "application/x-xz", kind: Kind{Format: Stream, Codec: Xz}},
	{name: "application/x-xz-compressed-tar", kind: Kind{Format: Tar, Codec: Xz}},
	{name: "application/x-zstd-compressed-tar", kind: Kind{Format: Tar, Codec: Zstd}},
	{name: "application/zip", kind: Kind{Format: Zip}},
	{name: "application/zstd", kind: Kind{Format: Stream, Codec: Zstd}},
}

// typeEntry is archiveTypes' entry for t, false for a type lys reads no
// archive of.
func typeEntry(t string) (archiveType, bool) {
	i, ok := slices.BinarySearchFunc(archiveTypes[:], t, func(e archiveType, t string) int { return strings.Compare(e.name, t) })
	if !ok {
		return archiveType{}, false
	}
	return archiveTypes[i], true
}

// OpensAsArchive reports whether a file of the type mimeType opens as
// an archive: lys reads it, and it is no document or package an app of
// its own opens.
func OpensAsArchive(mimeType string) bool {
	e, ok := typeEntry(mimeType)
	return ok && !e.ownApp
}

// KindOfType is the kind of archive the shared-mime-info type mimeType
// names, its aliases resolved by the caller; false for a type that
// names none lys reads.
func KindOfType(mimeType string) (Kind, bool) {
	e, ok := typeEntry(mimeType)
	return e.kind, ok
}
