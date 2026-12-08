package html

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/plist/plisttest"
)

// A link file reads as a page of its name, where it has one, and its
// target, a link to it: a .webloc in a binary or an XML property list, a
// Windows Internet shortcut, and a desktop entry of the Link type, named
// by its unlocalized Name.
func TestALinkFileReadsAsItsTarget(t *testing.T) {
	for name, c := range map[string]struct {
		file          []byte
		title, target string
	}{
		"binary webloc": {plisttest.Binary(map[string]any{"URL": "https://example.com/a"}), "https://example.com/a", "https://example.com/a"},
		"xml webloc": {[]byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n" +
			`<plist version="1.0"><dict><key>URL</key><string>https://example.com/b?x=1&amp;y=2</string></dict></plist>`), "https://example.com/b?x=1&y=2", "https://example.com/b?x=1&y=2"},
		"internet shortcut": {[]byte("\xef\xbb\xbf[InternetShortcut]\r\nURL=https://example.com/c\r\nIconIndex=0\r\n"), "https://example.com/c", "https://example.com/c"},
		"desktop link":      {[]byte("# a link\n[Desktop Entry]\nType=Link\nName[de]=Beispiel\nName=Example\nURL=https://example.com/d\n[Desktop Action x]\nURL=https://example.com/other\n"), "Example", "https://example.com/d"},
	} {
		d, err := Load(c.file)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		plain, _ := pageText(t, d, 0)
		links := pageLinks(t, d, 0)
		if d.Kind() != KindLink || d.Metadata().Title != c.title || !strings.Contains(plain, c.target) || len(links) != 1 || links[0] != c.target {
			t.Errorf("%s reads as %v titled %q saying %q leading to %v, want a link titled %q to %s", name, d.Kind(), d.Metadata().Title, plain, links, c.title, c.target)
		}
		d.Close()
	}
}

// A file that only looks like a link file is what it is: a desktop entry
// of another type and a file of another INI section are text, and a
// property list of more than a URL, binary or XML, is a property list;
// a link to no URL is invalid.
func TestAFileThatIsNoLinkIsWhatItIs(t *testing.T) {
	for name, file := range map[string]string{
		"an application":  "[Desktop Entry]\nType=Application\nName=Editor\nExec=editor\n",
		"another section": "[Settings]\nURL=https://example.com\n",
	} {
		d, err := Load([]byte(file))
		if err != nil || d.Kind() != KindText {
			t.Errorf("%s opens as %v, %v, want text", name, d.Kind(), err)
		}
	}
	for name, file := range map[string][]byte{
		"a shortcut to nothing":    []byte("[InternetShortcut]\nIconIndex=0\n"),
		"a desktop link to a word": []byte("[Desktop Entry]\nType=Link\nURL=example\n"),
		"a webloc to a number":     plisttest.Binary(map[string]any{"URL": int64(4)}),
	} {
		if _, err := Load(file); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s opens with %v, want invalid", name, err)
		}
	}
	for name, file := range map[string][]byte{
		"an xml list of no URL":   []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>Name</key><string>x</string></dict></plist>`),
		"an xml list of more":     []byte(`<plist version="1.0"><dict><key>URL</key><string>https://example.com</string><key>Name</key><string>x</string></dict></plist>`),
		"a binary list of more":   plisttest.Binary(map[string]any{"URL": "https://example.com", "Other": "x"}),
		"a binary list of no URL": plisttest.Binary(map[string]any{"Other": "x"}),
	} {
		if d, err := Load(file); err != nil || d.Kind() != KindPropertyList {
			t.Errorf("%s opens as %v, %v, want a property list", name, d, err)
		}
	}
}

func FuzzLinkFile(f *testing.F) {
	f.Add([]byte("[InternetShortcut]\r\nURL=https://example.com/c\r\n"))
	f.Add([]byte("[Desktop Entry]\nType=Link\nName=Example\nURL=https://example.com/d\n"))
	f.Add([]byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>URL</key><string>https://example.com</string></dict></plist>`))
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

// A desktop link is named in the reader's language, among its localized
// names, and by its plain name where none is the reader's.
func TestADesktopLinkIsNamedInTheReadersLanguage(t *testing.T) {
	read := func(entry string) string {
		t.Helper()
		b := []byte(entry)
		d, err := NewReaderWith(newByteReader(b), int64(len(b)), Options{Zone: time.UTC, Words: shoutingWords{}})
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		return d.Metadata().Title
	}
	if got := read("[Desktop Entry]\nType=Link\nName=Site\nName[en]=The site\nName[de]=Die Seite\nURL=https://example.com\n"); got != "The site" {
		t.Errorf("the link is named %q, want its English name", got)
	}
	if got := read("[Desktop Entry]\nType=Link\nName=Site\nName[de]=Die Seite\nURL=https://example.com\n"); got != "Site" {
		t.Errorf("the link is named %q, want its plain name", got)
	}
}
