# Archives from other projects

Archives that current RAR cannot write. The other fixtures here are written by the tools
their tests name. The tests check each archive against the CRC32 of its files, or the
SHA-256 its source gives.

## From SharpCompress

MIT, `LICENSE-SharpCompress.txt`. Copied from
[adamhathcock/sharpcompress](https://github.com/adamhathcock/sharpcompress/tree/510a67b9dbac6b325e0670ff1ae977d6f5fe945b/tests/TestArchives/Archives).
Each holds the files of `tests/TestArchives/Original` there.

| here | there | written by | unpack version |
| --- | --- | --- | --- |
| `rar15-sharpcompress.rar` | `Rar15.rar` | RAR 1.5x for DOS | 15 |
| `rar20-sharpcompress.rar` | `Rar2.rar` | RAR 2.x | 20, best method |
| `rar20-vol-sharpcompress.rar`, `.r00` to `.r05` | `Rar2.multi.rar`, `.r00` to `.r05` | RAR 2.x | 20, files split across volumes that end with no end block |

## From rarfile

ISC, `LICENSE-rarfile.txt`. Copied from
[markokr/rarfile](https://github.com/markokr/rarfile/tree/d2f7df6fc843dae356fd6b0a85971dc36fd6e757/test/files).

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar15-comment-rarfile.rar` | `rar15-comment.rar` | RAR 1.5x for DOS | an unpack 15 file and a stored one, with comments embedded in the main and file headers |
| `rar20-enc-rarfile.rar` | `rar202-comment-psw.rar` | RAR 2.02 for DOS | two unpack 20 files encrypted with RAR 2.0's cipher, password `password`; `rar202-comment-nopsw.rar` there stores the same files plainly |
| `rar20-unix-rarfile.rar` | `rar2-unix-owner.rar` | a RAR for Unix | an unpack 20 file, a Unix owner subblock and a RAR 2 recovery record |

## From rars

Apache-2.0, `LICENSE-rars.txt`. Copied from
[bitplane/rars](https://github.com/bitplane/rars/tree/e5b55488a777a888243fad033bb5f4e7b2038b0e/crates/rars/tests/fixtures/rar15_40/rar154).
The checksums are in
[bitplane/rar-research](https://github.com/bitplane/rar-research/tree/527fc544fef39ca4f8ef4d50f704c9a09e490572).

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar15-doc-rars.rar` | `doc_154_best.rar` | WinRAR 1.54, best method | 17 unpack 15 files of text, 4 to 100 KiB; the longer ones use the short code for matches 32 KiB or more back |
| `rar15-enc-rars.rar` | `readme_154_password.rar` | WinRAR 1.54, then encrypted by rars | the unpack 15 `README.md` of `readme_154_normal.rar` there, encrypted with RAR 1.5's cipher, password `password` |

## From RAR Test Files

CC0, `LICENSE-rar-test-files.txt`. Copied from
[ssokolow/rar-test-files](https://github.com/ssokolow/rar-test-files/tree/16b785c2b1b504e99fc307676e5369a26d3ce060/build).

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar3-av-ssokolow.rar` | `testfile.rar3.av.rar` | registered RAR 3.93 for DOS, `-m5 -av` | an unpack 29 `testfile.txt` and an authenticity record, a service subblock named `AV` |

## Not covered

There is no freely licensed archive by RAR itself for unpack version 26 (files past
2 GiB), RAR 2.0 audio blocks, RAR 2.0 distances from 0x40000, or the authenticity (`0x76`)
and signature (`0x79`) blocks of RAR 2.x.
