package html

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // a certificate's SHA-1 fingerprint, shown as macOS shows it, not a signature
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"
)

// IsCertificate reports the head of a file of certificates or keys: PEM
// (-----BEGIN ...) or DER, a sequence long enough to need a two- or
// three-byte length, as a certificate, PKCS #7 and PKCS #12 file is.
func IsCertificate(head []byte) bool {
	h := bytes.TrimLeft(bytes.TrimPrefix(head, bom), " \t\r\n")
	if bytes.HasPrefix(h, []byte("-----BEGIN ")) {
		return true
	}
	return len(head) >= 4 && head[0] == 0x30 && (head[1] == 0x82 || head[1] == 0x83)
}

// pemBlocks bounds the PEM blocks a file is read for.
const pemBlocks = 1 << 10

// certItem is a thing a file of certificates holds: a certificate, or,
// as a bare label (a private key, a certificate request, an encrypted
// part), what is not shown of it.
type certItem struct {
	cert *x509.Certificate
	bare Label
	note string
}

// openCertificates reads a file of certificates and keys: PEM blocks,
// DER certificates, a PKCS #7 bundle or a PKCS #12 file's unencrypted
// certificates. One page of what it holds: each certificate's subject,
// issuer, serial number, version, signature algorithm, validity in the
// reader's zone and whether it holds at the moment it is read (o.Now),
// public key, key usages, alternative names, whether it is an
// authority, and its fingerprints; a private key or a request named
// only, nothing of a key shown; a part protected by a password said so.
func openCertificates(r io.ReaderAt, size int64, o Options) (*Document, error) {
	b, err := readAll(r, size)
	if err != nil {
		return nil, err
	}
	var items []certItem
	if bytes.Contains(b[:min(len(b), 1024)], []byte("-----BEGIN ")) {
		items = pemItems(b)
	} else {
		items, err = derItems(b)
		if err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: no certificate or key in the file", ErrInvalid)
	}
	page := certificatesPage(items, o)
	item := Item{Path: htmlPath, Type: "text/html", Linear: true}
	d := &Document{kind: KindCertificate, spine: []Item{item}, manifest: []Item{item}}
	if items[0].cert != nil {
		d.meta.Title = certTitle(items[0].cert)
	}
	d.read = func(p string) ([]byte, error) {
		if p == htmlPath {
			return page, nil
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// pemItems are what a PEM file's blocks hold, in order: certificates, a
// PKCS #7 bundle's certificates, keys and requests named; a block of
// another type, or one that does not parse, is left out.
func pemItems(b []byte) []certItem {
	var items []certItem
	for range pemBlocks {
		var block *pem.Block
		block, b = pem.Decode(b)
		if block == nil {
			break
		}
		switch {
		case block.Type == "CERTIFICATE" || block.Type == "TRUSTED CERTIFICATE" || block.Type == "X509 CERTIFICATE":
			if c, err := x509.ParseCertificate(block.Bytes); err == nil {
				items = append(items, certItem{cert: c})
			}
		case block.Type == "PKCS7":
			if certs, err := pkcs7Certificates(block.Bytes); err == nil {
				items = append(items, certs...)
			}
		case strings.HasSuffix(block.Type, "PRIVATE KEY"):
			items = append(items, certItem{bare: LabelPrivateKey, note: strings.TrimSpace(strings.TrimSuffix(block.Type, "PRIVATE KEY"))})
		case strings.HasSuffix(block.Type, "CERTIFICATE REQUEST"):
			items = append(items, certItem{bare: LabelRequest})
		}
	}
	return items
}

// derItems are what a DER file holds: certificates, one after another, a
// PKCS #7 bundle's or a PKCS #12 file's.
func derItems(b []byte) ([]certItem, error) {
	if certs, err := x509.ParseCertificates(b); err == nil {
		items := make([]certItem, len(certs))
		for i, c := range certs {
			items[i] = certItem{cert: c}
		}
		return items, nil
	}
	if items, err := pkcs7Certificates(b); err == nil {
		return items, nil
	}
	items, err := pkcs12Items(b)
	if err != nil {
		return nil, fmt.Errorf("%w: neither certificates, PKCS #7 nor PKCS #12: %w", ErrInvalid, err)
	}
	return items, nil
}

// contentInfo is a CMS ContentInfo (RFC 5652): its type and its
// content, under its explicit [0] tag, whose Bytes are the content.
type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"optional,tag:0"`
}

// The content types and bags a PKCS #7 and #12 file is read by.
var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidEncryptedData = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 6}
	oidCertBag       = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 3}
	oidShroudedKey   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 2}
	oidKeyBag        = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 1}
	oidX509Cert      = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 22, 1}
)

// signedData is a CMS SignedData as far as its certificates.
type signedData struct {
	Version          int
	DigestAlgorithms asn1.RawValue
	ContentInfo      asn1.RawValue
	Certificates     asn1.RawValue `asn1:"optional,tag:0"`
}

// pkcs7Certificates are a PKCS #7 bundle's (.p7b, .p7c) certificates.
func pkcs7Certificates(b []byte) ([]certItem, error) {
	var ci contentInfo
	if rest, err := asn1.Unmarshal(b, &ci); err != nil || len(rest) > 0 {
		return nil, fmt.Errorf("a PKCS #7 content info: %w", errOrTrailing(err))
	}
	if !ci.Type.Equal(oidSignedData) {
		return nil, fmt.Errorf("a PKCS #7 content of type %v", ci.Type)
	}
	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, fmt.Errorf("a PKCS #7 signed data: %w", err)
	}
	certs, err := x509.ParseCertificates(sd.Certificates.Bytes)
	if err != nil {
		return nil, fmt.Errorf("a PKCS #7 bundle's certificates: %w", err)
	}
	items := make([]certItem, len(certs))
	for i, c := range certs {
		items[i] = certItem{cert: c}
	}
	return items, nil
}

// errOrTrailing is err, or, for none, that bytes followed.
func errOrTrailing(err error) error {
	if err != nil {
		return err
	}
	return errors.New("bytes after it")
}

// pfx is a PKCS #12 file (RFC 7292) as far as its authenticated safe.
type pfx struct {
	Version  int
	AuthSafe contentInfo
	MacData  asn1.RawValue `asn1:"optional"`
}

// safeBag is a PKCS #12 safe bag: its type, and its value under its
// explicit [0] tag, whose Bytes are the value.
type safeBag struct {
	ID    asn1.ObjectIdentifier
	Value asn1.RawValue `asn1:"tag:0"`
	Attrs asn1.RawValue `asn1:"optional,set"`
}

// certBag is a PKCS #12 certificate bag.
type certBag struct {
	ID   asn1.ObjectIdentifier
	Data []byte `asn1:"explicit,tag:0"`
}

// pkcs12Items are a PKCS #12 file's (.p12, .pfx) unencrypted
// certificates, its keys named, and each part encrypted with a password
// said so; nothing protected by a password is opened.
func pkcs12Items(b []byte) ([]certItem, error) {
	var p pfx
	if _, err := asn1.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("a PKCS #12 file: %w", err)
	}
	if !p.AuthSafe.Type.Equal(oidData) {
		return nil, fmt.Errorf("a PKCS #12 file of content %v", p.AuthSafe.Type)
	}
	var safe []byte
	if _, err := asn1.Unmarshal(p.AuthSafe.Content.Bytes, &safe); err != nil {
		return nil, fmt.Errorf("a PKCS #12 file's safe: %w", err)
	}
	var parts []contentInfo
	if _, err := asn1.Unmarshal(safe, &parts); err != nil {
		return nil, fmt.Errorf("a PKCS #12 file's safe contents: %w", err)
	}
	var items []certItem
	for _, part := range parts {
		switch {
		case part.Type.Equal(oidEncryptedData):
			items = append(items, certItem{bare: LabelProtected})
		case part.Type.Equal(oidData):
			var data []byte
			if _, err := asn1.Unmarshal(part.Content.Bytes, &data); err != nil {
				return nil, fmt.Errorf("a PKCS #12 file's data: %w", err)
			}
			var bags []safeBag
			if _, err := asn1.Unmarshal(data, &bags); err != nil {
				return nil, fmt.Errorf("a PKCS #12 file's bags: %w", err)
			}
			items = append(items, bagItems(bags)...)
		}
	}
	return items, nil
}

// bagItems are what PKCS #12 bags hold: certificates, and keys named.
func bagItems(bags []safeBag) []certItem {
	var items []certItem
	for _, bag := range bags {
		switch {
		case bag.ID.Equal(oidCertBag):
			var cb certBag
			if _, err := asn1.Unmarshal(bag.Value.Bytes, &cb); err != nil || !cb.ID.Equal(oidX509Cert) {
				continue
			}
			if c, err := x509.ParseCertificate(cb.Data); err == nil {
				items = append(items, certItem{cert: c})
			}
		case bag.ID.Equal(oidKeyBag), bag.ID.Equal(oidShroudedKey):
			items = append(items, certItem{bare: LabelPrivateKey})
		}
	}
	return items
}

// certTitle is what a certificate is called: its subject's common name,
// else its whole subject.
func certTitle(c *x509.Certificate) string {
	if c.Subject.CommonName != "" {
		return c.Subject.CommonName
	}
	return c.Subject.String()
}

// certificatesPage is the markup of what a file of certificates holds.
func certificatesPage(items []certItem, o Options) []byte {
	var b strings.Builder
	title := ""
	if items[0].cert != nil {
		title = certTitle(items[0].cert)
	}
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + xhtml.EscapeString(title) + `</title></head><body>`)
	for i, it := range items {
		style := composedBox
		if i > 0 {
			style += ";border-top:1px solid #c8c8c8;padding-top:12px;margin-top:12px"
		}
		b.WriteString(`<div style="` + style + `">`)
		if it.cert == nil {
			name := o.Words.Label(it.bare)
			if it.note != "" {
				name += " (" + it.note + ")"
			}
			b.WriteString(`<div style="font-size:17px;font-weight:bold">` + xhtml.EscapeString(name) + "</div></div>")
			continue
		}
		c := it.cert
		b.WriteString(`<div style="font-size:17px;font-weight:bold;margin-bottom:6px">` + xhtml.EscapeString(certTitle(c)) + "</div>")
		row := func(l Label, value string) {
			if value != "" {
				b.WriteString(`<div><b>` + xhtml.EscapeString(o.Words.Label(l)) + `</b> ` + xhtml.EscapeString(value) + "</div>")
			}
		}
		row(LabelSubjectName, c.Subject.String())
		row(LabelIssuerName, c.Issuer.String())
		row(LabelSerial, colonHex(c.SerialNumber.Bytes()))
		row(LabelVersion, strconv.Itoa(c.Version))
		row(LabelSignature, c.SignatureAlgorithm.String())
		if !o.Now.IsZero() {
			row(LabelStatus, o.Words.Label(validity(c, o.Now)))
		}
		row(LabelNotBefore, o.Words.DateTime(c.NotBefore.In(o.Zone)))
		row(LabelNotAfter, o.Words.DateTime(c.NotAfter.In(o.Zone)))
		row(LabelPublicKey, publicKey(c))
		row(LabelKeyUsage, strings.Join(keyUsages(c.KeyUsage), ", "))
		row(LabelExtKeyUsage, strings.Join(extKeyUsages(c), ", "))
		row(LabelAltNames, strings.Join(altNames(c), ", "))
		if c.BasicConstraintsValid {
			answer := LabelNo
			if c.IsCA {
				answer = LabelYes
			}
			row(LabelAuthority, o.Words.Label(answer))
		}
		sha := sha256.Sum256(c.Raw)
		row(LabelSHA256, colonHex(sha[:]))
		old := sha1.Sum(c.Raw) //nolint:gosec // a fingerprint, as macOS shows it
		row(LabelSHA1, colonHex(old[:]))
		b.WriteString("</div>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

// validity is whether a certificate is valid at now, expired or not yet
// valid.
func validity(c *x509.Certificate, now time.Time) Label {
	switch {
	case now.Before(c.NotBefore):
		return LabelNotYetValid
	case now.After(c.NotAfter):
		return LabelExpired
	}
	return LabelValid
}

// colonHex is bytes as pairs of capital hex digits, spaced.
func colonHex(b []byte) string {
	h := strings.ToUpper(hex.EncodeToString(b))
	var out strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(h[i : i+2])
	}
	return out.String()
}

// publicKey says a certificate's public key: its algorithm and size, or
// its curve.
func publicKey(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return "RSA " + strconv.Itoa(k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return c.PublicKeyAlgorithm.String()
}

// keyUsageNames are the key usages by the names RFC 5280 gives them.
var keyUsageNames = []struct {
	usage x509.KeyUsage
	name  string
}{
	{x509.KeyUsageDigitalSignature, "Digital Signature"}, {x509.KeyUsageContentCommitment, "Non-Repudiation"},
	{x509.KeyUsageKeyEncipherment, "Key Encipherment"}, {x509.KeyUsageDataEncipherment, "Data Encipherment"},
	{x509.KeyUsageKeyAgreement, "Key Agreement"}, {x509.KeyUsageCertSign, "Certificate Sign"}, {x509.KeyUsageCRLSign, "CRL Sign"},
	{x509.KeyUsageEncipherOnly, "Encipher Only"}, {x509.KeyUsageDecipherOnly, "Decipher Only"},
}

// keyUsages are the names of the key usages u holds.
func keyUsages(u x509.KeyUsage) []string {
	var out []string
	for _, k := range keyUsageNames {
		if u&k.usage != 0 {
			out = append(out, k.name)
		}
	}
	return out
}

// extKeyUsageNames are the extended key usages by their RFC 5280 names.
var extKeyUsageNames = map[x509.ExtKeyUsage]string{
	x509.ExtKeyUsageAny: "Any", x509.ExtKeyUsageServerAuth: "Server Authentication", x509.ExtKeyUsageClientAuth: "Client Authentication",
	x509.ExtKeyUsageCodeSigning: "Code Signing", x509.ExtKeyUsageEmailProtection: "Email Protection",
	x509.ExtKeyUsageTimeStamping: "Time Stamping", x509.ExtKeyUsageOCSPSigning: "OCSP Signing",
	x509.ExtKeyUsageIPSECEndSystem: "IPsec End System", x509.ExtKeyUsageIPSECTunnel: "IPsec Tunnel", x509.ExtKeyUsageIPSECUser: "IPsec User",
	x509.ExtKeyUsageMicrosoftServerGatedCrypto: "Microsoft Server Gated Crypto", x509.ExtKeyUsageNetscapeServerGatedCrypto: "Netscape Server Gated Crypto",
	x509.ExtKeyUsageMicrosoftCommercialCodeSigning: "Microsoft Commercial Code Signing", x509.ExtKeyUsageMicrosoftKernelCodeSigning: "Microsoft Kernel Code Signing",
}

// extKeyUsages are the names of a certificate's extended key usages, one
// Go does not know by its object identifier.
func extKeyUsages(c *x509.Certificate) []string {
	var out []string
	for _, u := range c.ExtKeyUsage {
		out = append(out, extKeyUsageNames[u])
	}
	for _, oid := range c.UnknownExtKeyUsage {
		out = append(out, oid.String())
	}
	return out
}

// altNames are a certificate's subject alternative names: DNS names,
// email addresses, IP addresses and URIs.
func altNames(c *x509.Certificate) []string {
	out := append([]string{}, c.DNSNames...)
	out = append(out, c.EmailAddresses...)
	for _, ip := range c.IPAddresses {
		out = append(out, ip.String())
	}
	for _, u := range c.URIs {
		out = append(out, u.String())
	}
	return out
}
