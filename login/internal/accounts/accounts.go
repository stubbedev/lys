// Package accounts is the people's accounts of the machine, as the login
// screen lists them.
package accounts

import (
	"bufio"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/stubbedev/lys/desktop/useraccount"
)

// User is one login account offered in the user list (users.rs).
type User struct {
	// Name is the login name greetd authenticates.
	Name string
	// UID keys the cursor record the account's last session left.
	UID uint32
	// DisplayName is the GECOS full name, else Name.
	DisplayName string
	// Home seeds ~/.face and the cursor read from dotfiles (it may be
	// unreadable).
	Home string
	// Icon is a readable avatar path, "" when none.
	Icon string
}

// Read reads the people's accounts from the passwd database, by the
// user ID range of login.defs.
func Read() []User {
	data, err := os.ReadFile(useraccount.PasswdPath)
	if err != nil {
		log.Printf("greeter: listing nobody: %v", err)
	}
	return usersOf(string(data), useraccount.ReadUIDRange(useraccount.LoginDefsPath))
}

// Load is what the user list offers: Read without the system
// accounts named, with the avatars resolved.
func Load(systemAccounts []string) []User {
	users := withoutSystem(Read(), systemAccounts)
	names := make([]string, len(users))
	for i := range users {
		users[i].Icon = useraccount.FindAvatar(users[i].Name, users[i].Home)
		names[i] = users[i].Name
	}
	log.Printf("greeter: listing %d login users: %s", len(users), strings.Join(names, " "))
	return users
}

func usersOf(passwd string, r useraccount.UIDRange) []User {
	people := useraccount.People(passwd, r)
	users := make([]User, len(people))
	for i, e := range people {
		users[i] = User{Name: e.Name, UID: e.UID, DisplayName: e.DisplayName(), Home: e.Home}
	}
	sort.SliceStable(users, func(i, j int) bool {
		return strings.ToLower(users[i].DisplayName) < strings.ToLower(users[j].DisplayName)
	})
	return users
}

// Remembered is the user last names, else the only user; false for
// neither.
func Remembered(users []User, last string) (User, bool) {
	for _, u := range users {
		if u.Name == last && last != "" {
			return u, true
		}
	}
	if len(users) == 1 {
		return users[0], true
	}
	return User{}, false
}

// AccountsServiceDir is where AccountsService left a file per
// account it knew, readable by root alone.
const AccountsServiceDir = "/var/lib/AccountsService/users"

// System is the users whose file in dir marks them a system
// account: on Ubuntu an administrator's spare account has a login shell
// and a regular UID, and only this tells it from a person's. An account
// without a file is a person's; one whose file cannot be read is
// logged and listed, as the list is a convenience and a wrongly short
// one would hide a person. Only root reads dir, so the display manager
// asks and hands the answer to the greeter.
func System(dir string, users []User) []string {
	var system []string
	for _, u := range users {
		marked, err := markedSystem(filepath.Join(dir, u.Name))
		if err != nil {
			log.Printf("greeter: listing %s: %v", u.Name, err)
			continue
		}
		if marked {
			system = append(system, u.Name)
		}
	}
	return system
}

func markedSystem(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // a file under AccountsServiceDir, named by a passwd entry
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && section == "User" && strings.TrimSpace(key) == "SystemAccount" {
			v := strings.TrimSpace(value)
			return v == "true" || v == "1", nil
		}
	}
	return false, sc.Err()
}

func withoutSystem(users []User, system []string) []User {
	listed := make([]User, 0, len(users))
	for _, u := range users {
		if slices.Contains(system, u.Name) {
			log.Printf("greeter: not listing %s: AccountsService marked it a system account", u.Name)
			continue
		}
		listed = append(listed, u)
	}
	return listed
}
