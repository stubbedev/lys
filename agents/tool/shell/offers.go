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

const (
	cargoFlags     = "-r -v -q -p= -F= -j= --release --all --workspace --package= --exclude= --all-features --no-default-features --features= --lib --bins --bin= --tests --test= --examples --example= --all-targets --verbose --quiet --locked --offline --frozen --message-format= --color= --jobs= --no-run --no-fail-fast --keep-going"
	containerLogs  = "-f -t -n= --follow --timestamps --tail= --since= --until="
	ghShows        = "-R= -q= -t= --repo= --json= --jq= --template="
	ghLists        = ghShows + " -s= -l= -a= -A= -L= -S= --state= --label= --assignee= --author= --limit= --search= --app="
	gitPicks       = "-n -s -m= -X= --no-commit --signoff --mainline= --strategy-option= --no-edit --continue --abort --skip --quit --no-gpg-sign"
	gitSwitches    = "--quiet --force --detach --track? --no-track --guess --no-guess --ours --theirs --merge --orphan= --progress --no-progress --ignore-skip-worktree-bits --overlay --no-overlay --ignore-other-worktrees"
	goFlags        = "-v -race -tags= -trimpath -x -n -p= -mod= -json"
	nixFlags       = "-L -v --print-build-logs --no-link --json --raw --show-trace --dry-run --refresh --offline --print-out-paths --all-systems"
	scriptFlags    = "-s --silent --if-present"
	systemctlFlags = "-l -a -q -n= -t= -p= --user --system --no-pager --full --all --quiet --lines= --no-block --state= --type= --property= --value --failed --plain --no-legend"
)

// offers are the commands of programs, and programs without commands, that
// have a rule of their own, with the flags that write no file elsewhere, run no
// program and send no file out. Whatever is not here, interpreters and programs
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
	bounded := func(before, name string, flags ...string) {
		add(offer{flags: flagsOf(flags...), most: many}, before, name)
	}
	add(offer{anything: true}, "", "kill", "killall", "pkill")
	bounded(git, "add", "-n -v -f -u -A -N --dry-run --verbose --force --update --all --no-all --intent-to-add --refresh --ignore-errors --ignore-missing --renormalize --chmod=")
	bounded(git, "branch", "-a -r -v -d -D -m -M -c -C -f -q -l -u= --list --all --remotes --verbose --delete --move --copy --force --quiet --show-current --contains --no-contains --merged --no-merged "+
		"--sort= --points-at= --color? --no-color --column? --no-column --track? --no-track --set-upstream-to= --unset-upstream")
	bounded(git, "checkout", "-b= -B= -q -f -d -l -m -t", gitSwitches)
	bounded(git, "cherry-pick", gitPicks, "-x --ff --allow-empty --allow-empty-message --keep-redundant-commits")
	bounded(git, "clean", "-d -f -n -q -x -X -e= --force --dry-run --quiet --exclude=")
	bounded(git, "commit", "-a -m= -q -v -s -n -i -o -C= --all --message= --quiet --verbose --signoff --no-verify --include --only --reuse-message= --amend --no-edit --allow-empty --allow-empty-message "+
		"--dry-run --short --author= --date= --fixup= --squash= --reset-author --status --no-status --cleanup= --no-gpg-sign")
	bounded(git, "merge", "-m= -q -v -n -X= --message= --quiet --verbose --strategy-option= --ff --no-ff --ff-only --squash --no-squash --commit --no-commit --stat --no-stat --no-verify --abort --continue --quit "+
		"--allow-unrelated-histories --no-edit --signoff --no-signoff --log? --no-log --autostash --no-autostash --no-gpg-sign --no-verify-signatures")
	bounded(git, "mv", "-f -k -n -v --force --dry-run --verbose")
	bounded(git, "reset", "-q -N --soft --mixed --hard --merge --keep --quiet --no-quiet --intent-to-add --no-refresh")
	bounded(git, "restore", "-s= -S -W -q -m --source= --staged --worktree --quiet --ours --theirs --merge --ignore-unmerged --overlay --no-overlay --progress --no-progress --ignore-skip-worktree-bits")
	bounded(git, "revert", gitPicks)
	bounded(git, "rm", "-f -r -n -q --force --cached --dry-run --quiet --ignore-unmatch --sparse")
	bounded(git, "switch", "-c= -C= -d -q -f -m -t --create= --force-create= --discard-changes", gitSwitches)
	bounded(git, "tag", "-a -d -l -f -i -n? -m= --annotate --delete --list --force --message= --contains --no-contains --merged --no-merged --sort= --points-at= --column? --no-column --color? --cleanup= --ignore-case --no-sign")
	add(offer{style: expression, flags: flagsOf("-all -c -cmd -short -src -u -ex"), most: many}, "go", "doc")
	add(offer{style: expression, flags: flagsOf("-n -x -mod="), most: many}, "go", "fmt")
	add(offer{style: expression, flags: flagsOf("-m -v -json"), most: many}, "go", "version")
	add(offer{style: expression, flags: flagsOf("-v -x -e -json -diff -m -vendor -go= -compat="), most: many}, "go mod", "download", "graph", "tidy", "verify", "why")
	bounded("gh issue", "comment", "-b= --body= --edit-last")
	bounded("gh issue", "create", "-t= -b= -l= -a= -m= -p= --title= --body= --label= --assignee= --milestone= --project=")
	bounded("gh issue", "list", ghLists, "-m= --milestone= --mention=")
	bounded("gh issue", "status", ghShows)
	bounded("gh issue", "view", ghShows, "-c --comments")
	bounded("gh pr", "checks", ghShows, "-i= --interval= --watch --fail-fast --required")
	bounded("gh pr", "comment", "-b= --body= --edit-last")
	bounded("gh pr", "create", "-t= -b= -B= -H= -d -f -l= -a= -r= -p= -m= --title= --body= --base= --head= --draft --fill --fill-first --fill-verbose --label= --assignee= --reviewer= --milestone= --project= --dry-run --no-maintainer-edit")
	bounded("gh pr", "diff", "-R= --repo= --color= --name-only --patch")
	bounded("gh pr", "list", ghLists, "-B= -H= -d --base= --head= --draft")
	bounded("gh pr", "status", ghShows, "-c --conflict-status")
	bounded("gh pr", "view", ghShows, "-c --comments")
	bounded("gh run", "list", ghShows, "-w= -b= -c= -e= -s= -u= -L= -a --workflow= --branch= --commit= --event= --status= --user= --limit= --created= --all")
	bounded("gh run", "view", ghShows, "-a= -j= -v --attempt= --job= --verbose --log --log-failed --exit-status")
	bounded("gh run", "watch", "-R= -i= --repo= --interval= --compact --exit-status")
	for _, containers := range []string{"docker", "podman"} {
		bounded(containers, "images", "-a -q -f= --all --quiet --digests --no-trunc --filter= --format=")
		bounded(containers, "inspect", "-f= -s --format= --size --type=")
		bounded(containers, "logs", containerLogs, "--details")
		bounded(containers, "ps", "-a -q -n= -l -s -f= --all --quiet --last= --latest --size --no-trunc --filter= --format=")
		bounded(containers, "restart", "-t= --time= --timeout=")
		bounded(containers, "start")
		bounded(containers, "stop", "-t= --time= --timeout=")
		bounded(containers+" compose", "down", "-t= --timeout= --remove-orphans")
		bounded(containers+" compose", "logs", containerLogs, "--no-color --no-log-prefix")
		bounded(containers+" compose", "ps", "-a -q --all --quiet --services --format= --status= --filter=")
		bounded(containers+" compose", "stop", "-t= --timeout=")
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

// offered is the name of a command that offers holds, word by word.
func offered(words []word) ([]string, bool) {
	name := words[0].text
	args := withoutLeads(name, words[1:])
	names := []string{name}
	for {
		o, ok := offers[strings.Join(names, " ")]
		if ok && o.names {
			if len(args) == 0 || args[0].glob >= 0 || !plain.MatchString(args[0].text) {
				return nil, false
			}
			names, args = append(names, args[0].text), args[1:]
		}
		if ok {
			if !o.anything {
				_, ok = o.read(args)
			}
			return names, ok
		}
		if len(names) == maxNamed || len(args) == 0 || args[0].glob >= 0 || !plain.MatchString(args[0].text) {
			return nil, false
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
