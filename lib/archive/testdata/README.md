# Archives other projects carry

The fixtures here were written for lys by the tools their tests name, except
the RAR 1.5 and 2.x archives below. No current RAR writes those formats, so
they come from the test suites of two other RAR readers, as real RAR 1.5 and
2.x wrote them. lys's own packers in `rarold_test.go` reach every code of the
formats; these archives make sure a misreading those packers share with the
reader still fails.

## From SharpCompress

MIT, `LICENSE-SharpCompress.txt`. Copied from
https://github.com/adamhathcock/sharpcompress/tree/510a67b9dbac6b325e0670ff1ae977d6f5fe945b/tests/TestArchives/Archives
under new names. Each holds the files of `tests/TestArchives/Original` there:
`exe/test.exe`, `jpg/test.jpg` and `тест.txt` with CRLF line ends. The tests
check them against those files' SHA-256 and each file's CRC32.

| here | there | written by | unpack version |
| --- | --- | --- | --- |
| `rar15-sharpcompress.rar` | `Rar15.rar` | RAR 1.5x for DOS (commit 8748314b5b) | 15 |
| `rar20-sharpcompress.rar` | `Rar2.rar` | RAR 2.x (commit dab157bb71) | 20, best method |
| `rar20-vol-sharpcompress.rar`, `.r00` to `.r05` | `Rar2.multi.rar`, `.r00` to `.r05` | RAR 2.x (commit dab157bb71) | 20, files split across volumes that end with no end block |

## From rarfile

ISC, `LICENSE-rarfile.txt`. Copied from
https://github.com/markokr/rarfile/tree/d2f7df6fc843dae356fd6b0a85971dc36fd6e757/test/files
under new names. Its tests hold only each file's CRC32 and the comments; the
plain contents here come from the stored files beside the packed ones.

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar15-comment-rarfile.rar` | `rar15-comment.rar` | RAR 1.5x for DOS | an unpack 15 file and a stored one, with comments embedded in the main and file headers |
| `rar20-enc-rarfile.rar` | `rar202-comment-psw.rar` | RAR 2.02 for DOS | two unpack 20 files encrypted with RAR 2.0's cipher, password `password`; `rar202-comment-nopsw.rar` there stores the same files plainly |
| `rar20-unix-rarfile.rar` | `rar2-unix-owner.rar` | a RAR for Unix, version unstated (added in commit c94c9691e3) | an unpack 20 file, a Unix owner subblock and a RAR 2 recovery record |
