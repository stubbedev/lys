// Package certtest makes certificates, and the files that hold them,
// for tests: the same bytes on every run.
package certtest

import (
	"crypto/ed25519"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"math/big"
	"net"
	"time"
)

// Chain is a certificate authority, "Test CA" of Example Org, and a
// certificate it issued for example.com (serial 01 02, valid through
// 2026, for www.example.com, 192.0.2.1 and admin@example.com, a server's
// and a client's), each DER, and the server's private key as PKCS #8.
func Chain() (ca, leaf, key []byte) {
	caKey := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 1
	leafKey := ed25519.NewKeyFromSeed(seed)
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA", Organization: []string{"Example Org"}},
		NotBefore: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	ca, err := x509.CreateCertificate(nil, caTemplate, caTemplate, caKey.Public(), caKey)
	if err != nil {
		panic(err)
	}
	caCert, err := x509.ParseCertificate(ca)
	if err != nil {
		panic(err)
	}
	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(0x0102), Subject: pkix.Name{CommonName: "example.com", Country: []string{"DK"}},
		NotBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC),
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:    []string{"www.example.com"}, IPAddresses: []net.IP{net.IPv4(192, 0, 2, 1)}, EmailAddresses: []string{"admin@example.com"},
	}
	leaf, err = x509.CreateCertificate(nil, leafTemplate, caCert, leafKey.Public(), caKey)
	if err != nil {
		panic(err)
	}
	key, err = x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		panic(err)
	}
	return ca, leaf, key
}

// PEM is blocks of each of certs, then a PRIVATE KEY block of key, then
// a CERTIFICATE REQUEST block.
func PEM(key []byte, certs ...[]byte) []byte {
	var out []byte
	for _, c := range certs {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c})...)
	}
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...)
	return append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: []byte{0x30, 0}})...)
}

// explicit is v under the context-specific tag 0, explicitly.
func explicit(v []byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: v}
}

func marshal(v any) []byte {
	b, err := asn1.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// contentInfo is a CMS ContentInfo.
type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue
}

// The object identifiers the files are made of.
var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidEncryptedData = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 6}
	oidCertBag       = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 3}
	oidShroudedKey   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 2}
	oidX509Cert      = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 22, 1}
)

// PKCS7 is a PKCS #7 bundle (.p7b) of certs: signed data of no signers.
func PKCS7(certs ...[]byte) []byte {
	var all []byte
	for _, c := range certs {
		all = append(all, c...)
	}
	sd := marshal(struct {
		Version          int
		DigestAlgorithms asn1.RawValue
		ContentInfo      struct{ Type asn1.ObjectIdentifier }
		Certificates     asn1.RawValue
		SignerInfos      asn1.RawValue
	}{
		Version:          1,
		DigestAlgorithms: asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true},
		ContentInfo:      struct{ Type asn1.ObjectIdentifier }{oidData},
		Certificates:     asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: all},
		SignerInfos:      asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true},
	})
	return marshal(contentInfo{Type: oidSignedData, Content: explicit(sd)})
}

// PKCS12 is a PKCS #12 file (.p12) of an unencrypted part holding certs
// and a shrouded key, and a part encrypted with a password.
func PKCS12(certs ...[]byte) []byte {
	type bag struct {
		ID    asn1.ObjectIdentifier
		Value asn1.RawValue
	}
	var bags []bag
	for _, c := range certs {
		cb := marshal(struct {
			ID   asn1.ObjectIdentifier
			Data asn1.RawValue
		}{oidX509Cert, explicit(marshal(c))})
		bags = append(bags, bag{oidCertBag, explicit(cb)})
	}
	bags = append(bags, bag{oidShroudedKey, explicit(marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true}))})
	plain := contentInfo{Type: oidData, Content: explicit(marshal(marshal(bags)))}
	sealed := contentInfo{Type: oidEncryptedData, Content: explicit(marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true}))}
	safe := marshal([]contentInfo{plain, sealed})
	return marshal(struct {
		Version  int
		AuthSafe contentInfo
	}{3, contentInfo{Type: oidData, Content: explicit(marshal(safe))}})
}
