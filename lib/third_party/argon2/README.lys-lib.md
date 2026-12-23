# golang.org/x/crypto/argon2 v0.61.0, patched for lys

A copy of golang.org/x/crypto/argon2 at v0.61.0 (BSD 3-Clause, LICENSE), its
non-test sources only, imported as `github.com/stubbedev/lys/lib/third_party/argon2`.
`secrets/internal/argon2id` derives collection and vault keys through it. BLAKE2b
stays golang.org/x/crypto's own.

## Patches

### The caller provides the matrix

`argon2.go`: `IDKey` fills a matrix the caller hands it, `Blocks(memory, threads)`
blocks of the exported type `Block`, and `initBlocks` no longer allocates one.
Upstream's `make([]block, memory)` puts all of it on the Go heap, 64 MiB for RFC
9106's second recommended option. There it raises the collector's next goal to twice
that, stays resident after it is collected, and is never cleared, although it is
derived from the password. A caller with a mapping of its own clears it and gives it
back once the key is out. The matrix must be zeroed: the first pass XORs into it.

The derivation is otherwise upstream's. Pinned by `argon2_test.go`: RFC 9106's test
vectors, and the same keys as upstream's `IDKey` over a table of parameters.

### Only what is used

`Key` (Argon2i) and the loong64 assembly are left out.

## Upstream status

Not offered upstream yet: it is an addition to a frozen API, not a bug fix.
