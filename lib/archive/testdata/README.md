# Archives other projects carry

The fixtures here were written for lys by the tools their tests name, except
the RAR archives below. No current RAR writes the RAR 1.5 and 2.x formats, so
they come from the test suites of other RAR readers, as real RAR 1.5 and 2.x
wrote them; and a signed RAR 3 archive needs a registered RAR, so it comes from
a collection of archives a licensed RAR wrote. lys's own packers in
`rarold_test.go` reach every code of the RAR 1.5 and 2.x formats; these
archives make sure a misreading those packers share with the reader still
fails.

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

## From rars

Apache-2.0, `LICENSE-rars.txt`; rars's `tests/fixtures/LICENSES.md` lists
both as made for rars. Copied from
https://github.com/bitplane/rars/tree/e5b55488a777a888243fad033bb5f4e7b2038b0e/crates/rars/tests/fixtures/rar15_40/rar154
under new names. rars took them from its research repository's
`fixtures/1.54/`, whose README says WinRAR 1.54 wrote them and gives their
SHA-256, which these match. Neither carries the `RARS` record rars writes into
every archive of its own.

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar15-doc-rars.rar` | `doc_154_best.rar` | WinRAR 1.54, best method | 17 unpack 15 files of text, 4 to 100 KiB; the longer ones use the short code for matches 32 KiB or more back |
| `rar15-enc-rars.rar` | `readme_154_password.rar` | WinRAR 1.54, then encrypted by rars | the unpack 15 `README.md` of `readme_154_normal.rar` there, its packed data encrypted with RAR 1.5's cipher and password `password`; RAR 3.93 tests it as sound |

The tests check the corpus against each file's CRC32 and the SHA-256 that
`fixtures/1.54/expected/doc_154_best.manifest.tsv` in
https://github.com/bitplane/rar-research/tree/527fc544fef39ca4f8ef4d50f704c9a09e490572
lists, and `README.md` against the SHA-256 of `expected/README.md` beside the
fixtures in rars. RAR 1.5's cipher there is rars's, not RAR's own output, so
the known answer it gives is RAR 3.93's acceptance of it.

## From RAR Test Files

CC0, `LICENSE-rar-test-files.txt`. Copied from
https://github.com/ssokolow/rar-test-files/tree/16b785c2b1b504e99fc307676e5369a26d3ce060/build
under a new name.

| here | there | written by | what it holds |
| --- | --- | --- | --- |
| `rar3-av-ssokolow.rar` | `testfile.rar3.av.rar` | registered RAR 3.93 for DOS, `-m5 -av` | an unpack 29 `testfile.txt` and an authenticity record, a service subblock named `AV` |

The test checks the file against `sources/testfile.txt` there.

## Not found

No permissively licensed archive written by real RAR was found for unpack
version 26 (files past 2 GiB), RAR 2.0's audio blocks of any channel count,
RAR 2.0 distances at or past 0x40000, or the old authenticity (`0x76`) and
signature (`0x79`) blocks of RAR 2.x. Searched: SharpCompress, rarfile,
libarchive (its RAR 2.0 samples are all stored), junrar (whose RAR 2.0 audio
and RAR 1.5 cipher samples are under the UnRAR licence, and whose audio sample
holds no audio block), node-unrar-js, unrar.rs, go-unarr, nwaples/rardecode
and a fork of it, Apache Tika, mholt/archiver, binwalk, fq, the compcol crate,
rars and its research repository (whose WinRAR 2.90 signature block is under
no licence, and which records that RAR 2.50 chose LZ over audio for every WAV
it was given), ssokolow/rar-test-files, and GitHub's code search by file name.
