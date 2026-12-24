package search

import (
	"context"
	"crypto/md5"  //nolint:gosec // a checksum people compare against, not a security measure
	"crypto/sha1" //nolint:gosec // a checksum people compare against, not a security measure
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// iconHash leads every hash row.
var iconHash launcher.Icon = launcher.IconName(symbolic.Hash)

// digest is one hash a row offers: the word that asks for it, its name,
// and a fresh hash.
type digest struct {
	word string
	name string
	new  func() hash.Hash
}

// The hashes answered for typed text, and those a file's actions copy.
var (
	sha256Digest = digest{word: "sha256 ", name: "SHA-256", new: sha256.New}
	md5Digest    = digest{word: "md5 ", name: "MD5", new: md5.New}
	digests      = []digest{
		sha256Digest,
		{word: "sha512 ", name: "SHA-512", new: sha512.New},
		{word: "sha1 ", name: "SHA-1", new: sha1.New},
		md5Digest,
	}
	fileDigests = []digest{sha256Digest, md5Digest}
)

// Hashes answers `sha256 …`, `sha512 …`, `sha1 …` and `md5 …` with the
// hex digest of the text after the word. Any other query costs a few
// comparisons.
type Hashes struct{}

// NewHashes builds it.
func NewHashes() *Hashes { return &Hashes{} }

// Spec implements Provider.
func (*Hashes) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*Hashes) prefixes() []string { return []string{"sha256", "sha512", "sha1", "md5"} }

// Answer implements Answerer.
func (*Hashes) Answer(query string) []Entry {
	for _, d := range digests {
		text, ok := typedArg(query, d.word)
		if !ok || text == "" {
			continue
		}
		h := d.new()
		h.Write([]byte(text))
		return []Entry{textAnswer("hash:"+d.word, shelllocale.T("launcher-hash-of-text", i18n.Str("hash", d.name)), iconHash, hex.EncodeToString(h.Sum(nil)))}
	}
	return nil
}

// Actions implements Provider.
func (*Hashes) Actions(e Entry) []Action { return textActions(e) }

// FileHashActions are Copy SHA-256 and Copy MD5 of the file at path,
// read when chosen; a file gone by then says so. FilesConfig.Hash takes
// it.
func FileHashActions(path string) []Action {
	out := make([]Action, 0, len(fileDigests))
	for _, d := range fileDigests {
		title := shelllocale.T("launcher-action-copy-hash", i18n.Str("hash", d.name))
		out = append(out, Action{Title: title, Icon: symbolic.Hash, Run: func(ctx context.Context) Outcome {
			sum, err := hashFile(ctx, path, d.new())
			switch {
			case errors.Is(err, fs.ErrNotExist):
				return goneFailure(path, err)
			case err != nil:
				return failed(title, err)
			}
			return Copy{Text: sum}
		}})
	}
	return out
}

// hashFile is h's hex digest of the file at path, read in pieces and
// given up once ctx ends.
func hashFile(ctx context.Context, path string, h hash.Hash) (string, error) {
	f, err := os.Open(path) //nolint:gosec // a file the user chose to hash
	if err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(h, ctxReader{ctx: ctx, r: f}); err != nil {
		return "", fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ctxReader is r, failing once ctx ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
