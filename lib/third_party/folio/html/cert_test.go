package html

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/folio/html/certtest"
)

// readsInOrder fails unless plain holds each of want, in order.
func readsInOrder(t *testing.T, plain string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(plain[at:], w)
		if i < 0 {
			t.Fatalf("the page reads %q, want %q after %q", plain, w, plain[:at])
		}
		at += i + len(w)
	}
}

// A PEM file reads as what it holds, in order: each certificate's
// subject, issuer, serial number, version, signature algorithm,
// validity, public key, key usages, alternative names, whether it is an
// authority and its fingerprints; a private key and a request named,
// nothing of the key shown.
func TestAPEMFileReadsAsItsCertificates(t *testing.T) {
	ca, leaf, key := certtest.Chain()
	d, err := Load(certtest.PEM(key, leaf, ca))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindCertificate || d.Metadata().Title != "example.com" {
		t.Errorf("the file is %v titled %q, want a certificate titled example.com", d.Kind(), d.Metadata().Title)
	}
	plain, _ := pageText(t, d, 0)
	sum := sha256.Sum256(leaf)
	readsInOrder(t, plain,
		"example.com", "Subject: CN=example.com,C=DK", "Issuer: CN=Test CA,O=Example Org", "Serial Number: 01 02", "Version: 3",
		"Signature Algorithm: Ed25519", "Not Before: Thursday 2026-01-01 00:00", "Not After: Thursday 2026-12-31 23:59",
		"Subject Public Key Info: Ed25519", "Key Usage: Digital Signature", "Extended Key Usage: Server Authentication, Client Authentication",
		"Subject Alternative Name: www.example.com, admin@example.com, 192.0.2.1", "CA: FALSE", "SHA-256: "+colonHex(sum[:]), "SHA-1:",
		"Test CA", "Key Usage: Certificate Sign, CRL Sign", "CA: TRUE",
		"PRIVATE KEY", "CERTIFICATE REQUEST",
	)
	for _, secret := range []string{base64.StdEncoding.EncodeToString(key)[:16], colonHex(key[len(key)-8:])} {
		if strings.Contains(plain, secret) {
			t.Errorf("the page shows the private key: %q", secret)
		}
	}
}

// A DER certificate, a PKCS #7 bundle and a PKCS #12 file read as their
// certificates; of the PKCS #12 file its key is named and its part
// protected by a password said so, nothing of either opened.
func TestDERCertificateFilesReadAsTheirCertificates(t *testing.T) {
	ca, leaf, _ := certtest.Chain()
	for name, c := range map[string]struct {
		file []byte
		want []string
	}{
		"der":      {leaf, []string{"example.com", "Serial Number: 01 02"}},
		"pkcs #7":  {certtest.PKCS7(leaf, ca), []string{"example.com", "Test CA"}},
		"pkcs #12": {certtest.PKCS12(leaf, ca), []string{"example.com", "Test CA", "PRIVATE KEY", "ENCRYPTED"}},
	} {
		d, err := Load(c.file)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if d.Kind() != KindCertificate {
			t.Errorf("%s reads as %v, want certificates", name, d.Kind())
		}
		plain, _ := pageText(t, d, 0)
		readsInOrder(t, plain, c.want...)
		d.Close()
	}
}

// A file that begins like certificates but holds none, as DER or as PEM
// of no block it knows, is invalid; only the head of such a file is
// told as one.
func TestAFileOfNoCertificateIsInvalid(t *testing.T) {
	for name, file := range map[string][]byte{
		"der junk": append([]byte{0x30, 0x82, 0x01, 0x00}, make([]byte, 256)...),
		"pem junk": []byte("-----BEGIN NOTHING-----\nAAAA\n-----END NOTHING-----\n"),
	} {
		if _, err := Load(file); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s opens with %v, want invalid", name, err)
		}
	}
	if IsCertificate([]byte("Notes -----BEGIN CERTIFICATE-----")) || IsCertificate([]byte{0x30, 0x10, 0x02}) || !IsCertificate([]byte("\n-----BEGIN CERTIFICATE-----")) {
		t.Error("the head of a certificate file is not told from others")
	}
}

// A certificate is said valid, expired or not yet valid at the moment
// the file is read; read at no known moment, its validity is not said.
func TestACertificatesValidityIsToldAtTheMomentItIsRead(t *testing.T) {
	_, leaf, _ := certtest.Chain()
	read := func(now time.Time) string {
		t.Helper()
		d, err := NewReaderWith(newByteReader(leaf), int64(len(leaf)), Options{Zone: time.UTC, Words: plainWords{}, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		plain, _ := pageText(t, d, 0)
		return plain
	}
	for _, c := range []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), "Status: VALID"},
		{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "Status: EXPIRED"},
		{time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC), "Status: NOT YET VALID"},
	} {
		if got := read(c.now); !strings.Contains(got, c.want) {
			t.Errorf("read at %v the page reads %q, want %q", c.now, got, c.want)
		}
	}
	if got := read(time.Time{}); strings.Contains(got, "Status:") {
		t.Errorf("read at no known moment the page reads %q, want no status", got)
	}
}

func FuzzCertificates(f *testing.F) {
	ca, leaf, key := certtest.Chain()
	f.Add(certtest.PEM(key, leaf))
	f.Add(certtest.PKCS7(leaf, ca))
	f.Add(certtest.PKCS12(leaf))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		if p, err := d.Page(0); err == nil {
			_, _ = p.ImageDPI(24)
		}
	})
}
