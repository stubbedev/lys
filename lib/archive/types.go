package archive

// mimeKinds are the shared-mime-info types of the archives lys reads,
// by the kind each names. A type is a hint for what a file holds;
// [Open] tells by the content.
var mimeKinds = map[string]Kind{
	"application/zip":                         {Format: Zip},
	"application/java-archive":                {Format: Zip},
	"application/vnd.android.package-archive": {Format: Zip},
	"application/x-xpinstall":                 {Format: Zip},
	"application/x-wheel+zip":                 {Format: Zip},
	"application/epub+zip":                    {Format: Zip},
	"application/vnd.comicbook+zip":           {Format: Zip},
	"application/x-tar":                       {Format: Tar},
	"application/x-compressed-tar":            {Format: Tar, Codec: Gzip},
	"application/x-bzip2-compressed-tar":      {Format: Tar, Codec: Bzip2},
	"application/x-bzip-compressed-tar":       {Format: Tar, Codec: Bzip2},
	"application/x-xz-compressed-tar":         {Format: Tar, Codec: Xz},
	"application/x-lzma-compressed-tar":       {Format: Tar, Codec: Lzma},
	"application/x-zstd-compressed-tar":       {Format: Tar, Codec: Zstd},
	"application/x-lzip-compressed-tar":       {Format: Tar, Codec: Lzip},
	"application/x-lz4-compressed-tar":        {Format: Tar, Codec: Lz4},
	"application/x-brotli-compressed-tar":     {Format: Tar, Codec: Brotli},
	"application/x-brotli":                    {Format: Stream, Codec: Brotli},
	"application/x-tarz":                      {Format: Tar, Codec: Compress},
	"application/gzip":                        {Format: Stream, Codec: Gzip},
	"application/x-bzip2":                     {Format: Stream, Codec: Bzip2},
	"application/x-bzip":                      {Format: Stream, Codec: Bzip2},
	"application/x-xz":                        {Format: Stream, Codec: Xz},
	"application/x-lzma":                      {Format: Stream, Codec: Lzma},
	"application/zstd":                        {Format: Stream, Codec: Zstd},
	"application/x-lzip":                      {Format: Stream, Codec: Lzip},
	"application/x-lz4":                       {Format: Stream, Codec: Lz4},
	"application/x-compress":                  {Format: Stream, Codec: Compress},
	"application/x-7z-compressed":             {Format: SevenZip},
	"application/vnd.rar":                     {Format: Rar},
	"application/vnd.comicbook-rar":           {Format: Rar},
	"application/x-cpio":                      {Format: Cpio},
	"application/x-archive":                   {Format: Ar},
	"application/vnd.debian.binary-package":   {Format: Ar},
	"application/x-rpm":                       {Format: Rpm},
	"application/x-cd-image":                  {Format: ISO},
	"application/vnd.efi.iso":                 {Format: ISO},
	"application/x-cpio-compressed":           {Format: Cpio, Codec: Gzip},
}

// ownApps are the archive types that are documents or packages of
// their own, which an app of their own opens rather than an archiver.
var ownApps = map[string]bool{
	"application/java-archive":                true,
	"application/vnd.android.package-archive": true,
	"application/x-xpinstall":                 true,
	"application/x-wheel+zip":                 true,
	"application/epub+zip":                    true,
	"application/vnd.comicbook+zip":           true,
	"application/vnd.comicbook-rar":           true,
	"application/vnd.debian.binary-package":   true,
	"application/x-rpm":                       true,
	"application/x-cd-image":                  true,
	"application/vnd.efi.iso":                 true,
}

// OpensAsArchive reports whether a file of the type mimeType opens as
// an archive: lys reads it, and it is no document or package an app of
// its own opens.
func OpensAsArchive(mimeType string) bool {
	_, ok := KindOfType(mimeType)
	return ok && !ownApps[mimeType]
}

// KindOfType is the kind of archive the shared-mime-info type mimeType
// names, its aliases resolved by the caller; false for a type that
// names none lys reads.
func KindOfType(mimeType string) (Kind, bool) {
	k, ok := mimeKinds[mimeType]
	return k, ok && readable(k)
}

// readable reports whether lys reads archives of k.
func readable(Kind) bool { return true }
