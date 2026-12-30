# golang.org/x/crypto/argon2

- **Upstream:** golang.org/x/crypto/argon2 v0.61.0, non-test sources
- **Licence:** BSD 3-Clause (`LICENSE`)
- **Used by:** `secrets/internal/argon2id`, for collection and vault keys

## Differences from upstream

- `IDKey` fills a matrix the caller provides, `Blocks(memory, threads)` blocks of the
  exported type `Block`. The caller can then clear what the password was derived into.
- `Key` (Argon2i) and the loong64 assembly are left out.

The matrix must be zeroed before the call: the first pass XORs into it.
