# Archives

## archive

`archive` reads, extracts and creates archives in pure Go. It tells a format by its
content and streams every entry.

```go
a, err := archive.Open("photos.tar.zst")
if err != nil {
	return err
}
defer a.Close()
free, err := archive.FreeSpace(dir)
if err != nil {
	return err
}
err = archive.Extract(ctx, a, dir, archive.Options{Limits: archive.DefaultLimits, Free: free})
```

`Walk` lists an archive without extracting it, and `Create` writes one:

```go
err := a.Walk(ctx, func(e archive.Entry, _ io.Reader) error {
	fmt.Println(e.Name, e.Size)
	return nil
})
if err != nil {
	return err
}

return archive.Create(ctx, out, archive.TargetTarZst, dir, []string{"photos"}, func(archive.Progress) {})
```

| Format | Extract | Create |
| --- | --- | --- |
| zip and zip64 (deflate, deflate64, bzip2, LZMA, zstd, xz; CP437 and Unicode-path names) | ✓ | ✓ |
| tar (ustar, pax, GNU long names and sparse files) | ✓ | |
| tar or a single file compressed with gzip, zstd, xz | ✓ | ✓ (tar.gz, tar.zst, tar.xz) |
| tar or a single file compressed with bzip2, lzma, lzip, lz4, brotli, Unix compress | ✓ | |
| 7z (LZMA, LZMA2, PPMd, BCJ, BCJ2, Delta, the ARM, ARM64, ARMT, PPC, SPARC, IA64 and RISC-V branch filters) | ✓ | |
| RAR 3, 4 and 5 (solid, filters, PPMd) | ✓ | |
| cpio (newc, crc, odc, binary), ar and Debian packages, RPM payloads, ISO 9660 (Rock Ridge, Joliet) | ✓ | |

- Encrypted zip, 7z and RAR archives open with `OpenWithPassword`.
- An archive split in volumes opens from any of them.
- `Extract` writes only inside its folder, and never applies an owner or a setuid,
  setgid or sticky bit.

| Error | Meaning |
| --- | --- |
| `ErrEncrypted`, `ErrPassword` | A password is missing, or wrong |
| `ErrMissingVolume` | A volume is missing; the error names it |
| `ErrUnsafePath`, `ErrUnsafeLink` | An entry or a link leads outside the folder |
| `ErrNoSpace`, `ErrBomb` | The contents would pass the free space, or `Options.Limits` |
| `ErrCorrupt` | A corrupt entry, in an `*EntryError` naming it |

## sevenzip

`sevenzip` reads 7z archives on its own: `List` the entries from the header,
`Open` and `Walk` their contents.

```go
entries, err := sevenzip.List(file, size)
```

## ppmd

`ppmd` is the PPMd variant H model that 7z and RAR compress text with. A format brings
its own `RangeDecoder`.
