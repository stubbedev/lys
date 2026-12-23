// Package bitwarden is an in-process Bitwarden client: the key
// hierarchy (master key, user key, RSA private key, organization keys),
// the EncString envelope, TOTP codes, and the identity and sync API, so
// lys-secrets reads a vault with no external daemon and wipes its keys
// on lock. Its Service is the vault package's Host.
package bitwarden

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // RSA-OAEP-SHA1 is Bitwarden's organization-key wrapping (EncString type 4)
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"hash"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/secrets/internal/argon2id"
	"github.com/stubbedev/lys/secrets/vault"
)

// KdfType names the master-password key derivation.
type KdfType int

// The KDFs the server reports at prelogin.
const (
	KdfPBKDF2   KdfType = 0
	KdfArgon2id KdfType = 1
)

// Kdf is an account's key derivation: its type and parameters, memory
// in MiB.
type Kdf struct {
	Type        KdfType
	Iterations  int
	Memory      int
	Parallelism int
}

// Bitwarden's floors: a server reporting weaker parameters is refused
// rather than trusted to derive a key.
const (
	minPBKDF2Iterations  = 5000
	minArgon2Iterations  = 2
	minArgon2MemoryMiB   = 16
	minArgon2Parallelism = 1
	masterKeyLen         = 32
	symmetricKeyLen      = 64
	serverAuthHashRounds = 1
	aesKeyLen            = 32
	hmacKeyLen           = 32
	hmacLen              = sha256.Size
	encStringIVLen       = aes.BlockSize
	redacted             = "[redacted]"
	stretchEncInfo       = "enc"
	stretchMacInfo       = "mac"
	encStringPartSep     = "|"
	encStringTypeSep     = "."
	sendKeyLen           = 16
	sendKeyName          = "send"
	sendKeyInfo          = "send"
	sendPasswordRounds   = 100000
	sendPasswordHashLen  = 32
	shareableKeySaltPre  = "bitwarden-"
)

// ErrInsufficientKdf reports KDF parameters under Bitwarden's floors.
var ErrInsufficientKdf = errors.New("bitwarden: insufficient KDF parameters")

func (k Kdf) validate() error {
	switch k.Type {
	case KdfPBKDF2:
		if k.Iterations < minPBKDF2Iterations {
			return fmt.Errorf("%w: PBKDF2 with %d iterations", ErrInsufficientKdf, k.Iterations)
		}
	case KdfArgon2id:
		if k.Iterations < minArgon2Iterations || k.Memory < minArgon2MemoryMiB || k.Parallelism < minArgon2Parallelism {
			return fmt.Errorf("%w: Argon2id t=%d m=%dMiB p=%d", ErrInsufficientKdf, k.Iterations, k.Memory, k.Parallelism)
		}
	default:
		return fmt.Errorf("bitwarden: unknown KDF type %d", k.Type)
	}
	return nil
}

// masterKey is the KDF output: it authenticates to the server (through
// its hash) and, stretched, unwraps the user key. It never leaves the
// package.
type masterKey struct{ b []byte }

// deriveMasterKey derives the master key from the password and the
// account email, trimmed and lowercased as every Bitwarden client does.
func deriveMasterKey(password, email string, kdf Kdf) (*masterKey, error) {
	if err := kdf.validate(); err != nil {
		return nil, err
	}
	salt := []byte(strings.ToLower(strings.TrimSpace(email)))
	switch kdf.Type {
	case KdfPBKDF2:
		b, err := pbkdf2.Key(sha256.New, password, salt, kdf.Iterations, masterKeyLen)
		if err != nil {
			return nil, fmt.Errorf("bitwarden: PBKDF2: %w", err)
		}
		return &masterKey{b: b}, nil
	default:
		iterations, errT := intconv.Exact[uint32](kdf.Iterations)
		memoryMiB, errM := intconv.Exact[uint32](kdf.Memory)
		parallelism, errP := intconv.Exact[uint8](kdf.Parallelism)
		if err := errors.Join(errT, errM, errP); err != nil {
			return nil, fmt.Errorf("bitwarden: Argon2id t=%d m=%dMiB p=%d: %w", kdf.Iterations, kdf.Memory, kdf.Parallelism, err)
		}
		if memoryMiB > math.MaxUint32/1024 {
			return nil, fmt.Errorf("bitwarden: Argon2id memory of %dMiB exceeds %dMiB", kdf.Memory, math.MaxUint32/1024)
		}
		sum := sha256.Sum256(salt)
		b, err := argon2id.Key([]byte(password), sum[:], argon2id.Cost{Time: iterations, MemKiB: memoryMiB * 1024, Threads: parallelism}, masterKeyLen)
		if err != nil {
			return nil, fmt.Errorf("bitwarden: %w", err)
		}
		return &masterKey{b: b}, nil
	}
}

// serverHash is the master password hash the identity server checks
// (HashPurpose::ServerAuthorization): PBKDF2 of the master key salted
// with the password, one round, base64.
func (m *masterKey) serverHash(password string) (string, error) {
	h, err := pbkdf2.Key(sha256.New, string(m.b), []byte(password), serverAuthHashRounds, masterKeyLen)
	if err != nil {
		return "", fmt.Errorf("bitwarden: master password hash: %w", err)
	}
	return base64.StdEncoding.EncodeToString(h), nil
}

// stretch is the master key expanded into an encryption and a MAC key
// (HKDF-Expand with the key as the PRK), what wraps a modern user key.
func (m *masterKey) stretch() (SymmetricKey, error) {
	enc, err := hkdf.Expand(sha256.New, m.b, stretchEncInfo, aesKeyLen)
	if err != nil {
		return SymmetricKey{}, fmt.Errorf("bitwarden: stretch the master key: %w", err)
	}
	mac, err := hkdf.Expand(sha256.New, m.b, stretchMacInfo, hmacKeyLen)
	if err != nil {
		return SymmetricKey{}, fmt.Errorf("bitwarden: stretch the master key: %w", err)
	}
	return SymmetricKey{enc: enc, mac: mac}, nil
}

// legacy is the master key used directly as an AES-256-CBC key, what
// wraps a user key of the deprecated type 0.
func (m *masterKey) legacy() SymmetricKey { return SymmetricKey{enc: append([]byte(nil), m.b...)} }

func (m *masterKey) wipe() { wipe(m.b) }

// SymmetricKey is an AES-256-CBC key with its HMAC-SHA256 key; a legacy
// key has no MAC key and opens only type 0 EncStrings. It formats as
// [redacted].
type SymmetricKey struct{ enc, mac []byte }

// symmetricKeyFrom splits a decrypted 64-byte key into its halves.
func symmetricKeyFrom(b []byte) (SymmetricKey, error) {
	if len(b) != symmetricKeyLen {
		return SymmetricKey{}, fmt.Errorf("bitwarden: a symmetric key is %d bytes, got %d", symmetricKeyLen, len(b))
	}
	return SymmetricKey{enc: append([]byte(nil), b[:aesKeyLen]...), mac: append([]byte(nil), b[aesKeyLen:]...)}, nil
}

// String and GoString keep the key out of logs and %v output.
func (k SymmetricKey) String() string { return redacted }

// GoString is String for %#v.
func (k SymmetricKey) GoString() string { return redacted }

// Wipe zeroes the key material.
func (k SymmetricKey) Wipe() {
	wipe(k.enc)
	wipe(k.mac)
}

// EncType is an EncString's algorithm.
type EncType int

// The EncString types this client opens; Bitwarden defines others
// (the deprecated RSA+HMAC 5 and 6, COSE 7), which parse as unsupported.
const (
	EncAesCbc256B64           EncType = 0
	EncAesCbc256HmacSha256B64 EncType = 2
	EncRsa2048OaepSha256B64   EncType = 3
	EncRsa2048OaepSha1B64     EncType = 4
)

// ErrUnsupportedEncType reports an EncString of a type this client does
// not open.
var ErrUnsupportedEncType = errors.New("bitwarden: unsupported EncString type")

// EncString is Bitwarden's encrypted value, "type.part|part|...":
// AES-CBC (iv, data[, mac]) or RSA-OAEP (data).
type EncString struct {
	Type          EncType
	IV, Data, MAC []byte
}

// encStringParts is how many parts an EncString of type t has, 0 for a type
// this client does not open.
func encStringParts(t EncType) int {
	switch t {
	case EncAesCbc256B64:
		return 2
	case EncAesCbc256HmacSha256B64:
		return 3
	case EncRsa2048OaepSha256B64, EncRsa2048OaepSha1B64:
		return 1
	default:
		return 0
	}
}

// ParseEncString parses s, checking the part count and the IV and MAC
// lengths its type requires.
func ParseEncString(s string) (EncString, error) { return parseEncString(s, nil) }

// encStringRoom is the room parseEncString needs to take s apart.
func encStringRoom(s string) int { return len(s) + base64.StdEncoding.DecodedLen(len(s)) }

// parseEncString is ParseEncString taking s apart in room, which the parts
// it returns then lie in.
func parseEncString(s string, room []byte) (EncString, error) {
	head, body, ok := strings.Cut(s, encStringTypeSep)
	if !ok {
		return EncString{}, errors.New("bitwarden: EncString without a type")
	}
	n, err := strconv.Atoi(head)
	if err != nil {
		return EncString{}, fmt.Errorf("bitwarden: EncString type %q: %w", head, err)
	}
	t := EncType(n)
	want := encStringParts(t)
	if want == 0 {
		return EncString{}, fmt.Errorf("%w %d", ErrUnsupportedEncType, t)
	}
	if got := strings.Count(body, encStringPartSep) + 1; got != want {
		return EncString{}, fmt.Errorf("bitwarden: EncString type %d has %d parts, want %d", t, got, want)
	}
	text := append(slices.Grow(room[:0], encStringRoom(s)), body...)
	decoded := text[len(text):]
	var parts [3][]byte
	for i := range want {
		var part []byte
		part, text, _ = bytes.Cut(text, []byte(encStringPartSep))
		start := len(decoded)
		if decoded, err = base64.StdEncoding.AppendDecode(decoded, part); err != nil {
			return EncString{}, fmt.Errorf("bitwarden: EncString type %d part %d: %w", t, i, err)
		}
		parts[i] = decoded[start:len(decoded):len(decoded)]
	}
	if want == 1 {
		return EncString{Type: t, Data: parts[0]}, nil
	}
	e := EncString{Type: t, IV: parts[0], Data: parts[1], MAC: parts[2]}
	if len(e.IV) != encStringIVLen {
		return EncString{}, fmt.Errorf("bitwarden: EncString IV is %d bytes, want %d", len(e.IV), encStringIVLen)
	}
	if t == EncAesCbc256HmacSha256B64 && len(e.MAC) != hmacLen {
		return EncString{}, fmt.Errorf("bitwarden: EncString MAC is %d bytes, want %d", len(e.MAC), hmacLen)
	}
	return e, nil
}

// ErrMAC reports an EncString whose MAC does not verify: the wrong key,
// or tampered data.
var ErrMAC = errors.New("bitwarden: EncString MAC mismatch")

// workspace is where openers take EncStrings apart and decrypt them. It holds
// plaintext, keys among it, until it is wiped.
type workspace struct {
	room  []byte
	mac   [hmacLen]byte
	chain [aes.BlockSize]byte
}

func (w *workspace) roomFor(s string) []byte {
	if n := encStringRoom(s); cap(w.room) < n {
		w.wipe()
		w.room = make([]byte, 0, 2*n)
	}
	return w.room
}

func (w *workspace) wipe() {
	wipe(w.room[:cap(w.room)])
	wipe(w.mac[:])
	wipe(w.chain[:])
}

// opener opens EncStrings under one key, whose HMAC and AES states are made
// once. Openers that share a workspace take turns, and what one opened there
// lasts until the next string is.
type opener struct {
	mac  hash.Hash
	cbc  cipher.BlockMode
	work *workspace
}

// opener is k ready to open strings in work.
func (k SymmetricKey) opener(work *workspace) *opener {
	block, err := aes.NewCipher(k.enc)
	if err != nil {
		panic(fmt.Sprintf("bitwarden: a %d-byte AES key is rejected: %v", len(k.enc), err))
	}
	o := &opener{cbc: cipher.NewCBCDecrypter(block, make([]byte, encStringIVLen)), work: work}
	if k.mac != nil {
		o.mac = hmac.New(sha256.New, k.mac)
	}
	return o
}

// open opens s, in the workspace.
func (o *opener) open(s string) ([]byte, error) {
	e, err := parseEncString(s, o.work.roomFor(s))
	if err != nil {
		return nil, err
	}
	return o.decrypt(e)
}

// decrypt opens an AES EncString over its own data. A MAC-carrying string
// needs a key with a MAC key and verifies before decrypting; a legacy type 0
// string opens only with a legacy key, so a type 0 string can never stand in
// for an authenticated one.
func (o *opener) decrypt(e EncString) ([]byte, error) {
	switch e.Type {
	case EncAesCbc256HmacSha256B64:
		if o.mac == nil {
			return nil, errors.New("bitwarden: an authenticated EncString needs a key with a MAC key")
		}
		o.mac.Reset()
		o.mac.Write(e.IV)
		o.mac.Write(e.Data)
		if subtle.ConstantTimeCompare(o.mac.Sum(o.work.mac[:0]), e.MAC) != 1 {
			return nil, ErrMAC
		}
	case EncAesCbc256B64:
		if o.mac != nil {
			return nil, errors.New("bitwarden: an unauthenticated EncString is refused under a key with a MAC key")
		}
	default:
		return nil, fmt.Errorf("bitwarden: EncString type %d is not symmetric", e.Type)
	}
	if len(e.Data) == 0 || len(e.Data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("bitwarden: ciphertext of %d bytes is not whole blocks", len(e.Data))
	}
	// CBC chains on the last ciphertext block it was given, so decrypting the
	// IV first, for nothing, sets it without a decrypter per string.
	o.cbc.CryptBlocks(o.work.chain[:], e.IV)
	o.cbc.CryptBlocks(e.Data, e.Data)
	return unpad(e.Data)
}

func unpad(padded []byte) ([]byte, error) {
	pad := int(padded[len(padded)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(padded) {
		return nil, errors.New("bitwarden: invalid PKCS#7 padding")
	}
	for _, b := range padded[len(padded)-pad:] {
		if int(b) != pad {
			return nil, errors.New("bitwarden: invalid PKCS#7 padding")
		}
	}
	return padded[:len(padded)-pad], nil
}

// Decrypt opens one AES EncString, leaving e as it is.
func (k SymmetricKey) Decrypt(e EncString) ([]byte, error) {
	e.Data = bytes.Clone(e.Data)
	return k.opener(new(workspace)).decrypt(e)
}

// DecryptString opens s as a UTF-8 string.
func (k SymmetricKey) DecryptString(s string) (string, error) {
	e, err := ParseEncString(s)
	if err != nil {
		return "", err
	}
	b, err := k.Decrypt(e)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (e EncString) String() string {
	b64 := base64.StdEncoding.EncodeToString
	parts := []string{}
	switch e.Type {
	case EncAesCbc256B64:
		parts = append(parts, b64(e.IV), b64(e.Data))
	case EncAesCbc256HmacSha256B64:
		parts = append(parts, b64(e.IV), b64(e.Data), b64(e.MAC))
	default:
		parts = append(parts, b64(e.Data))
	}
	return strconv.Itoa(int(e.Type)) + encStringTypeSep + strings.Join(parts, encStringPartSep)
}

func (k SymmetricKey) Encrypt(plain []byte) (EncString, error) {
	iv := make([]byte, encStringIVLen)
	if _, err := rand.Read(iv); err != nil {
		return EncString{}, fmt.Errorf("bitwarden: EncString IV: %w", err)
	}
	return k.encryptIV(plain, iv)
}

func (k SymmetricKey) EncryptString(s string) (string, error) {
	e, err := k.Encrypt([]byte(s))
	if err != nil {
		return "", err
	}
	return e.String(), nil
}

func (k SymmetricKey) EncryptBytes(plain []byte) ([]byte, error) {
	e, err := k.Encrypt(plain)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 1+len(e.IV)+len(e.MAC)+len(e.Data))
	out[0] = byte(e.Type) //nolint:gosec // EncType names values 0, 2, 3 and 4
	n := 1
	n += copy(out[n:], e.IV)
	n += copy(out[n:], e.MAC)
	copy(out[n:], e.Data)
	return out, nil
}

func (k SymmetricKey) DecryptBytes(raw []byte) ([]byte, error) {
	if len(raw) < 1+encStringIVLen+hmacLen+aes.BlockSize {
		return nil, fmt.Errorf("bitwarden: encrypted bytes of %d bytes are too short", len(raw))
	}
	t := EncType(raw[0])
	if t != EncAesCbc256HmacSha256B64 {
		return nil, fmt.Errorf("%w %d", ErrUnsupportedEncType, t)
	}
	n := 1
	iv := raw[n : n+encStringIVLen]
	n += encStringIVLen
	mac := raw[n : n+hmacLen]
	n += hmacLen
	return k.Decrypt(EncString{Type: t, IV: iv, Data: raw[n:], MAC: mac})
}

func (k SymmetricKey) encryptIV(plain, iv []byte) (EncString, error) {
	if k.mac == nil {
		return EncString{}, errors.New("bitwarden: refusing to encrypt under a key without a MAC key")
	}
	if len(iv) != encStringIVLen {
		return EncString{}, fmt.Errorf("bitwarden: EncString IV is %d bytes, want %d", len(iv), encStringIVLen)
	}
	block, err := aes.NewCipher(k.enc)
	if err != nil {
		return EncString{}, fmt.Errorf("bitwarden: AES key: %w", err)
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	padded := make([]byte, len(plain)+pad)
	copy(padded, plain)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(pad)
	}
	defer wipe(padded)
	data := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(data, padded)
	m := hmac.New(sha256.New, k.mac)
	m.Write(iv)
	m.Write(data)
	return EncString{Type: EncAesCbc256HmacSha256B64, IV: append([]byte(nil), iv...), Data: data, MAC: m.Sum(nil)}, nil
}

func deriveShareableKey(secret []byte, name, info string) (SymmetricKey, error) {
	b, err := hkdf.Key(sha256.New, secret, []byte(shareableKeySaltPre+name), info, symmetricKeyLen)
	if err != nil {
		return SymmetricKey{}, fmt.Errorf("bitwarden: derive the %s key: %w", name, err)
	}
	defer wipe(b)
	return symmetricKeyFrom(b)
}

func deriveSendKey(material []byte) (SymmetricKey, error) {
	if len(material) != sendKeyLen {
		return SymmetricKey{}, fmt.Errorf("bitwarden: a Send key is %d bytes, got %d", sendKeyLen, len(material))
	}
	return deriveShareableKey(material, sendKeyName, sendKeyInfo)
}

func sendPasswordHash(password string, material []byte) (string, error) {
	h, err := pbkdf2.Key(sha256.New, password, material, sendPasswordRounds, sendPasswordHashLen)
	if err != nil {
		return "", fmt.Errorf("bitwarden: hash the Send password: %w", err)
	}
	return base64.StdEncoding.EncodeToString(h), nil
}

// decryptRSA opens an RSA-OAEP EncString with the account's private key.
func decryptRSA(priv *rsa.PrivateKey, e EncString) ([]byte, error) {
	switch e.Type {
	case EncRsa2048OaepSha256B64:
		return rsa.DecryptOAEP(sha256.New(), nil, priv, e.Data, nil)
	case EncRsa2048OaepSha1B64:
		return rsa.DecryptOAEP(sha1.New(), nil, priv, e.Data, nil) //nolint:gosec // type 4 is defined as OAEP with SHA-1
	default:
		return nil, fmt.Errorf("bitwarden: EncString type %d is not RSA", e.Type)
	}
}

// Keyring is an unlocked account's keys: the user key, the RSA private
// key, and each organization's key. Wipe zeroes them all.
type Keyring struct {
	User    SymmetricKey
	private *rsa.PrivateKey
	Orgs    map[string]SymmetricKey
}

// String keeps the keyring out of logs and %v output.
func (k *Keyring) String() string { return redacted }

// GoString is String for %#v.
func (k *Keyring) GoString() string { return redacted }

// UnlockInput is what unlocking needs: the master password, the account
// email and KDF, the master-key-wrapped user key, the user-key-wrapped
// private key, and the organization keys wrapped for the private key.
type UnlockInput struct {
	Password, Email string
	Kdf             Kdf
	UserKey         string
	PrivateKey      string
	OrgKeys         map[string]string
}

// Unlock derives the master key and opens the key hierarchy. A user key
// that does not verify is vault.ErrWrongPassword; any other key that
// does not open is an error naming it.
func Unlock(in UnlockInput) (*Keyring, error) {
	mk, err := deriveMasterKey(in.Password, in.Email, in.Kdf)
	if err != nil {
		return nil, err
	}
	defer mk.wipe()
	return unlockWith(mk, in.UserKey, in.PrivateKey, in.OrgKeys)
}

// unlockWith opens the hierarchy under an already derived master key.
func unlockWith(mk *masterKey, userKey, privateKey string, orgKeys map[string]string) (*Keyring, error) {
	user, err := unwrapUserKey(mk, userKey)
	if err != nil {
		return nil, err
	}
	kr := &Keyring{User: user, Orgs: map[string]SymmetricKey{}}
	if privateKey != "" {
		der, err := user.DecryptString(privateKey)
		if err != nil {
			kr.Wipe()
			return nil, fmt.Errorf("bitwarden: private key: %w", err)
		}
		key, err := x509.ParsePKCS8PrivateKey([]byte(der))
		wipe([]byte(der))
		if err != nil {
			kr.Wipe()
			return nil, fmt.Errorf("bitwarden: private key: %w", err)
		}
		rk, ok := key.(*rsa.PrivateKey)
		if !ok {
			kr.Wipe()
			return nil, fmt.Errorf("bitwarden: private key is %T, want RSA", key)
		}
		kr.private = rk
	}
	if err := kr.SetOrgKeys(orgKeys); err != nil {
		kr.Wipe()
		return nil, err
	}
	return kr, nil
}

// openers are a keyring's keys ready to open the strings of one pass over a
// vault, in one workspace the pass wipes.
type openers struct {
	user *opener
	orgs map[string]*opener
	work *workspace
}

func (k *Keyring) openers() *openers {
	work := new(workspace)
	o := &openers{user: k.User.opener(work), orgs: make(map[string]*opener, len(k.Orgs)), work: work}
	for id, org := range k.Orgs {
		o.orgs[id] = org.opener(work)
	}
	return o
}

// SetOrgKeys replaces the organization keys with orgKeys, each opened
// with the private key: a sync after a membership change brings new
// ones and drops old ones. On an error the previous keys stay.
func (k *Keyring) SetOrgKeys(orgKeys map[string]string) error {
	next := make(map[string]SymmetricKey, len(orgKeys))
	fail := func(err error) error {
		for _, o := range next {
			o.Wipe()
		}
		return err
	}
	for id, wrapped := range orgKeys {
		if k.private == nil {
			return fail(errors.New("bitwarden: organization keys without a private key"))
		}
		e, err := ParseEncString(wrapped)
		if err != nil {
			return fail(fmt.Errorf("bitwarden: organization %s key: %w", id, err))
		}
		raw, err := decryptRSA(k.private, e)
		if err != nil {
			return fail(fmt.Errorf("bitwarden: organization %s key: %w", id, err))
		}
		org, err := symmetricKeyFrom(raw)
		wipe(raw)
		if err != nil {
			return fail(fmt.Errorf("bitwarden: organization %s key: %w", id, err))
		}
		next[id] = org
	}
	for _, o := range k.Orgs {
		o.Wipe()
	}
	k.Orgs = next
	return nil
}

// unwrapUserKey opens the user key: a type 2 wrapping with the
// stretched master key, a legacy type 0 with the master key itself.
func unwrapUserKey(mk *masterKey, wrapped string) (SymmetricKey, error) {
	e, err := ParseEncString(wrapped)
	if err != nil {
		return SymmetricKey{}, fmt.Errorf("bitwarden: user key: %w", err)
	}
	var key SymmetricKey
	switch e.Type {
	case EncAesCbc256HmacSha256B64:
		if key, err = mk.stretch(); err != nil {
			return SymmetricKey{}, err
		}
	case EncAesCbc256B64:
		key = mk.legacy()
	default:
		return SymmetricKey{}, fmt.Errorf("bitwarden: user key EncString type %d", e.Type)
	}
	defer key.Wipe()
	raw, err := key.Decrypt(e)
	if errors.Is(err, ErrMAC) {
		return SymmetricKey{}, vault.ErrWrongPassword
	}
	if err != nil {
		// A legacy wrapping has no MAC: a wrong password shows as bad
		// padding or a key of the wrong length.
		if e.Type == EncAesCbc256B64 {
			return SymmetricKey{}, vault.ErrWrongPassword
		}
		return SymmetricKey{}, fmt.Errorf("bitwarden: user key: %w", err)
	}
	defer wipe(raw)
	uk, err := symmetricKeyFrom(raw)
	if err != nil && e.Type == EncAesCbc256B64 {
		return SymmetricKey{}, vault.ErrWrongPassword
	}
	return uk, err
}

// Wipe zeroes every key; the keyring is unusable after.
func (k *Keyring) Wipe() {
	k.User.Wipe()
	for id, o := range k.Orgs {
		o.Wipe()
		delete(k.Orgs, id)
	}
	if k.private != nil {
		k.private.D.SetInt64(0)
		for _, p := range k.private.Primes {
			p.SetInt64(0)
		}
		k.private = nil
	}
}

// wipe zeroes b. Go's collector may have copied a buffer before; this
// clears the copy the client still holds.
func wipe(b []byte) { clear(b) }
