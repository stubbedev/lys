// Package webarchivetest writes Safari web archives for tests.
package webarchivetest

import (
	"github.com/stubbedev/lys/lib/plist/plisttest"
)

// resource is a web archive's resource dictionary.
func resource(url, mime, encoding string, data []byte) map[string]any {
	r := map[string]any{"WebResourceURL": url, "WebResourceMIMEType": mime, "WebResourceData": data}
	if encoding != "" {
		r["WebResourceTextEncodingName"] = encoding
	}
	return r
}

// Sample is a web archive of https://example.com/page/ saved in
// Windows-1252: titled "Saved page", "Café" as its heading, a picture
// named by its absolute address (red, 40 by 40), one named relatively
// (blue) and one by a stylesheet's url() (green, its subresource a
// stylesheet the page links), and a link out to https://example.com/other.
func Sample(red, blue, green []byte) []byte {
	page := []byte(`<html><head><title>Saved page</title><link rel="stylesheet" href="../style.css"></head><body style="margin:0">` +
		"<h1>Caf\xe9</h1>" + `<img src="https://example.com/img/red.png" style="width:40px;height:40px;display:block">` +
		`<img src="img/blue.png" style="width:40px;height:40px;display:block"><div class="green"></div>` +
		`<p><a href="https://example.com/other">a link</a></p></body></html>`)
	return plisttest.Binary(map[string]any{
		"WebMainResource": resource("https://example.com/page/", "text/html", "windows-1252", page),
		"WebSubresources": []any{
			resource("https://example.com/img/red.png", "image/png", "", red),
			resource("https://example.com/page/img/blue.png", "image/png", "", blue),
			resource("https://example.com/style.css", "text/css", "utf-8", []byte(`.green{width:40px;height:40px;background-image:url("img/green.png")}`)),
			resource("https://example.com/img/green.png", "image/png", "", green),
		},
	})
}
