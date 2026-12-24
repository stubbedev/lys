package settings

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/posixlocale"
)

func TestTheLocaleConfKeepsItsOtherLinesAndDropsAClearedKey(t *testing.T) {
	files := newMemFiles(map[string]string{"/cfg/locale.conf": "# mine\nLANG=en_GB.UTF-8\n"})
	c := localeConf{files: files, path: "/cfg/locale.conf"}
	if err := c.write(posixlocale.Time, "de_DE.UTF-8"); err != nil {
		t.Fatal(err)
	}
	if err := c.write(posixlocale.LangEnv, ""); err != nil {
		t.Fatal(err)
	}
	if got := files.text(t, "/cfg/locale.conf"); got != "# mine\nLC_TIME=de_DE.UTF-8\n" {
		t.Fatalf("the file reads %q", got)
	}
	values, _, err := c.read()
	if err != nil || len(values) != 1 || values[posixlocale.Time] != "de_DE.UTF-8" {
		t.Fatalf("read %v, %v", values, err)
	}
}

func TestAMissingLocaleConfIsEmptyAndIsCreatedWithItsDirectory(t *testing.T) {
	files := newMemFiles(nil)
	c := localeConf{files: files, path: "/home/me/.config/locale.conf"}
	if values, lines, err := c.read(); err != nil || len(values) != 0 || lines != nil {
		t.Fatalf("a missing file reads %v %q, %v", values, lines, err)
	}
	if err := c.write(posixlocale.Paper, "en_US.UTF-8"); err != nil {
		t.Fatal(err)
	}
	if got := files.text(t, c.path); got != posixlocale.Paper+"=en_US.UTF-8\n" {
		t.Fatalf("the new file reads %q", got)
	}
}

func TestALocaleConfThatCannotBeReadIsNeitherReadNorWritten(t *testing.T) {
	files := newMemFiles(nil)
	if err := files.MkdirAll("/cfg/locale.conf", 0o755); err != nil {
		t.Fatal(err)
	}
	c := localeConf{files: files, path: "/cfg/locale.conf"}
	if _, _, err := c.read(); err == nil || !strings.Contains(err.Error(), c.path) {
		t.Fatalf("a directory read as the file: %v", err)
	}
	if err := c.write(posixlocale.Time, "C"); err == nil {
		t.Fatal("a file that cannot be read was written")
	}
}
