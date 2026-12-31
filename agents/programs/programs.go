// Package programs is what the user, or a project, may name for the agents to
// start: hooks, MCP servers and language servers. Settings asks it before it
// writes one.
package programs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// maxFile is how large a file that names them may be.
	maxFile = 1 << 20
	// Most is how many of a kind a project, or the user, may name.
	Most = 64
)

// Few refuses more of a kind, what in the plural, than there may be.
func Few(what string, named int) error {
	if named > Most {
		return fmt.Errorf("it names %d %s, more than %d", named, what, Most)
	}
	return nil
}

// Read is what such a file at path holds, nil when there is none.
func Read(path string) ([]byte, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err == nil && len(data) > maxFile {
		err = fmt.Errorf("it is larger than %d bytes", maxFile)
	}
	return data, err
}

// Strict reads data that has nothing in it that into does not take.
func Strict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("something follows the object")
	}
	return nil
}

// plain are the names a rule can hold: nothing in them is a wildcard.
var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// CheckName refuses a name that no rule could hold.
func CheckName(name string) error {
	if !plain.MatchString(name) {
		return fmt.Errorf("%q is no name for one; take letters, digits, - and _", name)
	}
	return nil
}

// CheckCommand refuses a command that is no program and its arguments.
func CheckCommand(command []string) error {
	if len(command) == 0 || command[0] == "" {
		return errors.New("it has no command, which is a list of a program and its arguments")
	}
	for _, word := range command {
		if strings.ContainsRune(word, 0) {
			return errors.New("its command holds a zero byte")
		}
	}
	return nil
}

// CheckOwn refuses a command of the user that would be another program in each
// project.
func CheckOwn(command []string) error {
	if program := command[0]; strings.ContainsRune(program, filepath.Separator) && !filepath.IsAbs(program) {
		return fmt.Errorf("write %s from the root of the file system", program)
	}
	return nil
}
