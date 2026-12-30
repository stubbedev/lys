// Command docshots is what the manual's pictures need besides the apps: an
// IMAP server that serves a folder of messages, a pointer and a keyboard.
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

const usage = "usage: docshots imap ADDRESS USER PASSWORD MESSAGES CERTIFICATE | docshots click|move X Y WIDTH HEIGHT | docshots drag X Y X Y WIDTH HEIGHT | docshots switch SECONDS"

// pointing is what the pointer is to do.
type pointing int

const (
	pointClick pointing = iota
	pointMove
	pointDrag
)

// pointings are the verbs of the pointer, and how many numbers each takes.
var pointings = map[string]struct {
	verb    pointing
	numbers int
}{"click": {pointClick, 4}, "move": {pointMove, 4}, "drag": {pointDrag, 6}}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "docshots:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 6 && args[0] == "imap" {
		return serveMail(args[1], imapmemserver.NewUser(args[2], args[3]), args[4], args[5])
	}
	if len(args) == 2 && args[0] == "switch" {
		held, err := time.ParseDuration(args[1] + "s")
		if err != nil {
			return fmt.Errorf("read how long to hold the key: %w", err)
		}
		return switchWindows(held)
	}
	if len(args) > 0 {
		if p, ok := pointings[args[0]]; ok && len(args)-1 == p.numbers {
			return point(p.verb, args[1:])
		}
	}
	return errors.New(usage)
}

// point moves the pointer to X Y, and has it do what verb says: press there,
// or press and let go at a second X Y. The last two of args are the size of the
// screen.
func point(verb pointing, args []string) error {
	at := make([]uint32, len(args))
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
	width, height := at[len(at)-2], at[len(at)-1]
	if err := pointer.MotionAbsolute(at[0], at[1], width, height); err != nil {
		return fmt.Errorf("move the pointer: %w", err)
	}
	if verb == pointMove {
		return pointer.Roundtrip()
	}
	if err := pointer.Button(evdev.BTNLeft, true); err != nil {
		return fmt.Errorf("press the pointer's button: %w", err)
	}
	if verb == pointDrag {
		if err := pull(pointer, [4]uint32(at[:4]), width, height); err != nil {
			return err
		}
	}
	if err := pointer.Button(evdev.BTNLeft, false); err != nil {
		return fmt.Errorf("let go of the pointer's button: %w", err)
	}
	return pointer.Roundtrip()
}

// pull moves the pressed pointer along way in steps, as a hand does.
func pull(pointer *vinput.Device, way [4]uint32, width, height uint32) error {
	const steps = 20
	for i := uint32(1); i <= steps; i++ {
		x, y := (way[0]*(steps-i)+way[2]*i)/steps, (way[1]*(steps-i)+way[3]*i)/steps
		if err := pointer.MotionAbsolute(x, y, width, height); err != nil {
			return fmt.Errorf("drag the pointer: %w", err)
		}
		if err := pointer.Roundtrip(); err != nil {
			return fmt.Errorf("drag the pointer: %w", err)
		}
	}
	return nil
}

// switchWindows taps Tab with Alt down, and lets go of Alt after held.
func switchWindows(held time.Duration) error {
	keyboard, err := vinput.Dial("", vinput.Options{Keyboard: true})
	if err != nil {
		return fmt.Errorf("make a keyboard: %w", err)
	}
	defer keyboard.Close()
	press := func(code uint32, down bool) error {
		if err := keyboard.Key(code, down); err != nil {
			return fmt.Errorf("press key %d: %w", code, err)
		}
		return keyboard.Roundtrip()
	}
	if err := errors.Join(press(evdev.KeyLeftAlt, true), press(evdev.KeyTab, true), press(evdev.KeyTab, false)); err != nil {
		return err
	}
	time.Sleep(held)
	return press(evdev.KeyLeftAlt, false)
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
