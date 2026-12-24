// Package bodytest writes Internet messages (.eml files) for tests.
package bodytest

import (
	"encoding/base64"
	"strings"
)

// Sample is a message from André <andre@example.com> to two people,
// "Café menu" its subject in an encoded word, sent on 2 March 2026 at
// 09:30 +0100. Its HTML body, in ISO-8859-1 and quoted-printable,
// headed "Café", draws pic (a picture it names by Content-ID, 40 by 40),
// names a picture on the network, and links to https://example.com/menu;
// its plain alternative reads "Plain alternative". It carries menu.pdf,
// of 1200 bytes, as an attachment.
func Sample(pic []byte) []byte {
	lines := []string{
		"Return-Path: <andre@example.com>",
		"Message-ID: <1@example.com>",
		"From: =?ISO-8859-1?Q?Andr=E9?= <andre@example.com>",
		"To: Bea <bea@example.com>, carl@example.com",
		"Subject: =?UTF-8?Q?Caf=C3=A9_menu?=",
		"Date: Mon, 2 Mar 2026 09:30:00 +0100",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="mixed"`,
		"",
		"--mixed",
		`Content-Type: multipart/alternative; boundary="alt"`,
		"",
		"--alt",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Plain alternative",
		"--alt",
		`Content-Type: multipart/related; boundary="rel"`,
		"",
		"--rel",
		"Content-Type: text/html; charset=iso-8859-1",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		`<html><head><style>h1{color:#00f}</style></head><body style=3D"margin:0"><h1>Caf=E9</h1>`,
		`<img src=3D"cid:pic@example.com" style=3D"width:40px;height:40px;display:block">=`,
		`<img src=3D"https://example.com/remote.png" style=3D"width:40px;height:40px;display:block">=`,
		`<p><a href=3D"https://example.com/menu">the menu</a></p></body></html>`,
		"--rel",
		"Content-Type: image/png",
		"Content-Transfer-Encoding: base64",
		"Content-ID: <pic@example.com>",
		"",
		wrapped(base64.StdEncoding.EncodeToString(pic)),
		"--rel--",
		"--alt--",
		"--mixed",
		`Content-Type: application/pdf; name="menu.pdf"`,
		`Content-Disposition: attachment; filename="menu.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		wrapped(base64.StdEncoding.EncodeToString(make([]byte, 1200))),
		"--mixed--",
		"",
	}
	return []byte(strings.Join(lines, "\r\n"))
}

// Attaching is a message from Bea, "Notes" its subject, whose plain body
// reads "See the attachment." and which carries data, of type media,
// as an attachment named name.
func Attaching(name, media string, data []byte) []byte {
	lines := []string{
		"Message-ID: <2@example.com>",
		"From: Bea <bea@example.com>",
		"Subject: Notes",
		"Date: Tue, 3 Mar 2026 10:00:00 +0000",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="mixed"`,
		"",
		"--mixed",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"See the attachment.",
		"--mixed",
		"Content-Type: " + media,
		`Content-Disposition: attachment; filename="` + name + `"`,
		"Content-Transfer-Encoding: base64",
		"",
		wrapped(base64.StdEncoding.EncodeToString(data)),
		"--mixed--",
		"",
	}
	return []byte(strings.Join(lines, "\r\n"))
}

// wrapped is base64 in lines of 76 characters.
func wrapped(s string) string {
	var lines []string
	for len(s) > 76 {
		lines = append(lines, s[:76])
		s = s[76:]
	}
	return strings.Join(append(lines, s), "\r\n")
}

// Damaged is a message of two HTML parts that each nest deeper than an HTML
// parser follows, so neither its text nor its page can be made.
func Damaged() []byte {
	const part = "--b\r\nContent-Type: text/html\r\n\r\n"
	deep := strings.Repeat("<div>", 600) + "\r\n"
	return []byte("Content-Type: multipart/mixed; boundary=b\r\n\r\n" + part + "x" + deep + part + "y" + deep + "--b--\r\n")
}
