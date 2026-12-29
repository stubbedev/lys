package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
)

// offer is a command that the user may allow by its name, whatever it is told
// within its grammar.
type offer struct {
	grammar
	// anything lifts the grammar, for a command that no flag makes run
	// another program.
	anything bool
	// names has the word after it be part of the name.
	names bool
}

var anything = offer{anything: true}

const (
	cargoFlags     = "-r -v -q -p= -F= -j= --release --all --workspace --package= --exclude= --all-features --no-default-features --features= --lib --bins --bin= --tests --test= --examples --example= --all-targets --verbose --quiet --locked --offline --frozen --message-format= --color= --jobs= --no-run --no-fail-fast --keep-going"
	goFlags        = "-v -race -tags= -trimpath -x -n -p= -mod= -json"
	nixFlags       = "-L -v --print-build-logs --no-link --json --raw --show-trace --dry-run --refresh --offline --print-out-paths --all-systems"
	scriptFlags    = "-s --silent --if-present"
	systemctlFlags = "-l -a -q -n= -t= -p= --user --system --no-pager --full --all --quiet --lines= --no-block --state= --type= --property= --value --failed --plain --no-legend"
)

// offers are the commands of programs, and programs without commands, that
// have a rule of their own. Whatever is not here, interpreters and programs
// that run others among them, is allowed only for the text it was asked with.
var offers = func() map[string]offer {
	all := map[string]offer{
		"cargo fmt": {grammar: grammar{flags: flagsOf("-v -q -p= --all --check --package= --verbose --quiet"), most: 0}},
		"git stash": {grammar: grammar{flags: flagsOf("-u -a -m= -q -k -S --include-untracked --all --message= --quiet --keep-index --staged --index"), most: many}},
		"go test": {grammar: grammar{style: expression, most: many, flags: flagsOf(goFlags,
			"-run= -skip= -count= -short -timeout= -bench= -benchmem -benchtime= -cover -covermode= -coverpkg= -cpu= -failfast -fullpath -fuzz= -fuzztime= -list= -parallel= -shuffle= -vet=")}},
		"npm test":  {grammar: grammar{flags: flagsOf(scriptFlags)}},
		"pnpm test": {grammar: grammar{flags: flagsOf(scriptFlags)}},
		"yarn test": {grammar: grammar{flags: flagsOf(scriptFlags)}},
	}
	add := func(o offer, before string, names ...string) {
		for _, name := range names {
			all[strings.TrimSpace(before+" "+name)] = o
		}
	}
	add(anything, "", "chgrp", "chmod", "chown", "cp", "kill", "killall", "ln", "mkdir", "mktemp", "mv", "pkill", "rm", "rmdir", "tee", "touch", "truncate")
	add(anything, git, "add", "branch", "checkout", "cherry-pick", "clean", "commit", "merge", "mv", "reset", "restore", "revert", "rm", "switch", "tag")
	add(anything, "go", "doc", "fmt", "mod", "version")
	add(anything, "gh issue", "comment", "create", "list", "status", "view")
	add(anything, "gh pr", "checks", "comment", "create", "diff", "list", "status", "view")
	add(anything, "gh run", "list", "view", "watch")
	for _, containers := range []string{"docker", "podman"} {
		add(anything, containers, "images", "inspect", "logs", "ps", "restart", "start", "stop")
		add(anything, containers+" compose", "down", "logs", "ps", "stop")
	}
	add(offer{style: expression, flags: flagsOf(goFlags), most: many}, "go", "build", "list", "vet")
	add(offer{flags: flagsOf(cargoFlags), most: many}, "cargo", "build", "check", "clippy", "doc", "test")
	add(offer{flags: flagsOf(nixFlags), most: many}, "nix", "build", "eval", "log", "path-info", "search")
	add(offer{flags: flagsOf(nixFlags), most: many}, "nix flake", "check", "metadata", "show")
	add(offer{flags: flagsOf(scriptFlags), names: true}, "npm", "run")
	add(offer{flags: flagsOf(scriptFlags), names: true}, "pnpm", "run")
	add(offer{flags: flagsOf(scriptFlags), names: true}, "yarn", "run")
	add(offer{flags: flagsOf(systemctlFlags), most: many}, "systemctl", "cat", "is-active", "is-enabled", "is-failed", "list-dependencies",
		"list-timers", "list-unit-files", "list-units", "reload", "restart", "show", "start", "status", "stop")
	return all
}()

// leads are the flags that may stand between a program and its command.
var leads = map[string][]string{
	git:         {"--no-pager"},
	"systemctl": {"--user", "--no-pager"},
}

func withoutLeads(program string, args []word) []word {
	for len(args) > 0 && args[0].glob < 0 && slices.Contains(leads[program], args[0].text) {
		args = args[1:]
	}
	return args
}

// plain is a word that can be part of the name of a rule.
var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:.-]*$`)

// maxNamed is how many words the name of an offer has at most.
const maxNamed = 3

func ruleOf(names ...string) string {
	return ruleShell + config.MCPNounSeparator + strings.Join(names, config.MCPNounSeparator)
}

// offered is the rule of a command that offers holds.
func offered(words []word) (string, bool) {
	name := words[0].text
	args := withoutLeads(name, words[1:])
	names := []string{name}
	for {
		o, ok := offers[strings.Join(names, " ")]
		if ok && o.names {
			if len(args) == 0 || args[0].glob >= 0 || !plain.MatchString(args[0].text) {
				return "", false
			}
			names, args = append(names, args[0].text), args[1:]
		}
		if ok {
			if !o.anything {
				_, ok = o.read(args)
			}
			return ruleOf(names...), ok
		}
		if len(names) == maxNamed || len(args) == 0 || args[0].glob >= 0 || !plain.MatchString(args[0].text) {
			return "", false
		}
		names, args = append(names, args[0].text), args[1:]
	}
}

// exactly is the rule of the program name in one command and no other: the
// same text from the same directory.
func exactly(name, command, dir string) string {
	sum := sha256.Sum256([]byte(dir + "\x00" + command))
	return ruleOf(filepath.Base(name), "="+hex.EncodeToString(sum[:8]))
}
