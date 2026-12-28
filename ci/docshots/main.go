// Command docshots is what the manual's pictures need besides the apps: an
// IMAP server that serves a folder of messages, and a pointer.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/mail/third_party/goimap"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver"
	"github.com/stubbedev/lys/mail/third_party/goimap/imapserver/imapmemserver"
)

const usage = "usage: docshots imap ADDRESS USER PASSWORD MESSAGES CERTIFICATE | docshots click|move X Y WIDTH HEIGHT"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "docshots:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 6 && args[0] == "imap":
		return serveMail(args[1], imapmemserver.NewUser(args[2], args[3]), args[4], args[5])
	case len(args) == 5 && (args[0] == "click" || args[0] == "move"):
		return point(args[0] == "click", args[1:])
	}
	return errors.New(usage)
}

func point(click bool, args []string) error {
	var at [4]uint32
	for i, arg := range args {
		n, err := strconv.ParseUint(arg, 10, 32)
		if err != nil {
			return fmt.Errorf("read the position: %w", err)
		}
		at[i] = uint32(n)
	}
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		return fmt.Errorf("make a pointer: %w", err)
	}
	defer pointer.Close()
	if err := pointer.MotionAbsolute(at[0], at[1], at[2], at[3]); err != nil {
		return fmt.Errorf("move the pointer: %w", err)
	}
	if click {
		for _, down := range []bool{true, false} {
			if err := pointer.Button(evdev.BTNLeft, down); err != nil {
				return fmt.Errorf("press the pointer's button: %w", err)
			}
		}
	}
	return pointer.Roundtrip()
}

func serveMail(address string, user *imapmemserver.User, messages, certificate string) error {
	if err := fill(user, messages); err != nil {
		return err
	}
	cert, err := selfSigned(certificate)
	if err != nil {
		return err
	}
	mem := imapmemserver.New()
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:   imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}, imap.CapMove: {}},
		Logger: log.New(io.Discard, "", 0),
	})
	ln, err := tls.Listen("tcp", address, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	return srv.Serve(ln)
}

// fill makes a mailbox of each directory in messages, with its files in the
// order of their names; one whose name ends in S.eml has been read.
func fill(user *imapmemserver.User, messages string) error {
	folders, err := os.ReadDir(messages)
	if err != nil {
		return fmt.Errorf("list the folders: %w", err)
	}
	for _, folder := range folders {
		if err := user.Create(folder.Name(), nil); err != nil {
			return fmt.Errorf("make the folder %s: %w", folder.Name(), err)
		}
		files, err := filepath.Glob(filepath.Join(messages, folder.Name(), "*.eml"))
		if err != nil {
			return fmt.Errorf("list %s: %w", folder.Name(), err)
		}
		for _, file := range files {
			if err := deliver(user, folder.Name(), file); err != nil {
				return fmt.Errorf("deliver %s: %w", file, err)
			}
		}
	}
	return nil
}

func deliver(user *imapmemserver.User, folder, file string) error {
	raw, err := os.ReadFile(file) //nolint:gosec // a message of the folder the caller names
	if err != nil {
		return err
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	sent, err := msg.Header.Date()
	if err != nil {
		return err
	}
	options := &imap.AppendOptions{Time: sent}
	if strings.HasSuffix(file, "S.eml") {
		options.Flags = []imap.Flag{imap.FlagSeen}
	}
	_, err = user.Append(folder, literal{bytes.NewReader(raw)}, options)
	return err
}

type literal struct{ *bytes.Reader }

func (l literal) Size() int64 { return l.Reader.Size() }

// selfSigned makes a certificate for this machine and writes it to path, for
// the mail service to trust.
func selfSigned(path string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("make a key: %w", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, DNSNames: []string{"localhost"},
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("sign the certificate: %w", err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil { //nolint:gosec // the certificate file the caller names
		return tls.Certificate{}, fmt.Errorf("write the certificate: %w", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
