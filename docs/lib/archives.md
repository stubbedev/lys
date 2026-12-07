# Archives

## archive

`archive` reads, extracts and creates archives in pure Go. It tells a format by
its content, never by the file's name alone, and streams every entry, so no
archive and no whole entry is held in memory.

| Format | Extract | Create |
| --- | --- | --- |
| zip and zip64 (deflate, deflate64, bzip2, LZMA, zstd, xz; CP437 and Unicode-path names) | ✓ | ✓ |
| tar (ustar, pax, GNU long names and sparse files) | ✓ | |
| tar or a single file compressed with gzip, zstd, xz | ✓ | ✓ (tar.gz, tar.zst, tar.xz) |
| tar or a single file compressed with bzip2, lzma, lzip, lz4, brotli, Unix compress | ✓ | |
| 7z (LZMA, LZMA2, PPMd, BCJ, BCJ2, Delta, the ARM, ARM64, ARMT, PPC, SPARC, IA64 and RISC-V branch filters) | ✓ | |
| RAR 3, 4 and 5 (solid, filters, PPMd) | ✓ | |
| cpio (newc, crc, odc, binary), ar and Debian packages, RPM payloads, ISO 9660 (Rock Ridge, Joliet) | ✓ | |

Encrypted zip (ZipCrypto, WinZip AES), 7z (AES-256, contents and headers) and
RAR (AES-128 and AES-256, files and headers) open with `OpenWithPassword`;
without a password they fail with `ErrEncrypted`, with a wrong one with
`ErrPassword`. An archive split in volumes (`name.7z.001`…, `name.z01`… and
`name.zip`, `name.partN.rar`, `name.rar` and `name.r00`…) opens from any of
them; a volume missing is `ErrMissingVolume`, naming it.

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

`Extract` writes only inside its folder: an entry named outside it, or through
a link the archive made, is `ErrUnsafePath`; a link leading out of it is
`ErrUnsafeLink`. It never applies an owner or a setuid, setgid or sticky bit,
and stops with `ErrNoSpace` or `ErrBomb` before writing past the free space or
the limits of `Limits`. A corrupt entry is `ErrCorrupt` in an `*EntryError`
naming it. `Walk` lists an archive without extracting it, and `Create` writes
zip, tar.gz, tar.zst or tar.xz.

## sevenzip

`sevenzip` reads 7z archives on its own: `List` the entries from the header,
`Open` and `Walk` their contents. `archive` reads 7z through it.

## ppmd

`ppmd` is the PPMd variant H model 7z and RAR compress text with. Each format
brings its own range decoder through `RangeDecoder`.
