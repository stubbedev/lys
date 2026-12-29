package shell

import (
	"regexp"
	"slices"
	"strings"
)

// reader is a program that only reads while it is told no more than its
// grammar holds.
type reader struct {
	grammar
	// here reads the directory it runs in when it is given no file.
	here bool
	// words are operands that are no files.
	words bool
	// also is what else must hold of what it was given.
	also func(said) bool
}

const (
	helps  = " --help --version"
	hashes = "-b -t -z --binary --tag --text --zero" + helps
	greps  = "-E -F -G -P -i -v -w -x -c -l -L -m= -o -q -s -b -H -h -n -T -Z -z -a -I -r -U -y -e= -f< -A= -B= -C= -d= -D= -# --color? --colour? " +
		"--extended-regexp --fixed-strings --basic-regexp --perl-regexp --ignore-case --no-ignore-case --invert-match --word-regexp --line-regexp --count " +
		"--files-with-matches --files-without-match --max-count= --only-matching --quiet --silent --no-messages --byte-offset --with-filename --no-filename " +
		"--line-number --initial-tab --null --null-data --text --recursive --regexp= --file< --after-context= --before-context= --context= " +
		"--directories= --devices= --include= --exclude= --exclude-from< --exclude-dir= --binary-files= --line-buffered" + helps

	gofmtShows = "-d -e -l -r= -s"

	gitDiffs = "-p -u -s -U= --unified= --patch --no-patch --raw --stat? --numstat --shortstat --name-only --name-status --summary --color? --no-color --word-diff? --word-diff-regex= " +
		"--color-words? -M? -C? -B? -D -R -a -w -b -W -z -S= -G= --text --minimal --patience --histogram --diff-filter= --pickaxe-regex --pickaxe-all --exit-code --quiet --check --relative? " +
		"--no-renames --find-renames? --find-copies? --ignore-all-space --ignore-space-change --ignore-space-at-eol --ignore-blank-lines --function-context --inter-hunk-context= " +
		"--submodule? --no-ext-diff --no-textconv --full-index --abbrev? --compact-summary --dirstat? --no-prefix"
	gitRevisions = "-n= -# --max-count= --skip= --since= --after= --until= --before= --author= --committer= --grep= --all --branches? --tags? --remotes? --merges --no-merges --first-parent " +
		"--reverse --topo-order --date-order --author-date-order --left-right --left-only --right-only --cherry --cherry-pick --cherry-mark --boundary --full-history --simplify-merges " +
		"--ancestry-path? --not --all-match --invert-grep -i -E -F -P --oneline --pretty? --format= --abbrev-commit --no-abbrev-commit --date= --graph --parents --children"
	gitLogs = gitDiffs + " " + gitRevisions + " --decorate? --no-decorate --decorate-refs= --follow -L= -m -c --cc --diff-merges= --source --notes? --no-notes --mailmap --no-mailmap --use-mailmap --no-use-mailmap"
)

// readers are held to the manuals of GNU coreutils, grep, diffutils,
// findutils, util-linux, binutils, file, tree, fd, ripgrep and bash. Left out
// are flags that write, that run another program, that read files named in
// a file, that follow the links below a directory to print what they lead to,
// and that say how much memory or how many threads to use.
var readers = map[string]reader{
	"basename":  {grammar: grammar{flags: flagsOf("-a -s= -z --multiple --suffix= --zero", helps), most: many}, words: true},
	"cat":       {grammar: grammar{flags: flagsOf("-A -b -e -E -n -s -t -T -u -v --show-all --number-nonblank --show-ends --number --squeeze-blank --show-tabs --show-nonprinting", helps), most: many, still: true}},
	"cksum":     {grammar: grammar{flags: flagsOf("-a= -l= -z --algorithm= --length= --untagged --tag --raw --base64 --zero", helps), most: many}},
	"cmp":       {grammar: grammar{flags: flagsOf("-b -i= -l -n= -s --print-bytes --ignore-initial= --verbose --bytes= --quiet --silent", helps), most: 4}},
	"column":    {grammar: grammar{flags: flagsOf("-t -x -L -e -J -s= -o= -c= -N= -R= -H= -n= --table --fillrows --table-empty-lines --json --separator= --output-separator= --output-width= --table-columns= --table-right= --table-hide= --table-name=", helps), most: many}},
	"comm":      {grammar: grammar{flags: flagsOf("-1 -2 -3 -z --check-order --nocheck-order --output-delimiter= --total --zero-terminated", helps), most: 2}},
	"cut":       {grammar: grammar{flags: flagsOf("-b= -c= -d= -f= -n -s -z --bytes= --characters= --delimiter= --fields= --complement --only-delimited --output-delimiter= --zero-terminated", helps), most: many, still: true}},
	"date":      {grammar: grammar{flags: flagsOf("-d= -I? -R -u -r< --date= --iso-8601? --rfc-email --rfc-3339= --utc --universal --reference<", helps), most: 1, fixed: true}, words: true, also: onlyFormats},
	"df":        {grammar: grammar{flags: flagsOf("-a -B= -h -H -i -k -l -P -t= -T -x= --all --block-size= --human-readable --si --inodes --local --no-sync --output? --portability --total --type= --print-type --exclude-type=", helps), most: many}},
	"diff":      {grammar: grammar{flags: flagsOf("-q -s -c -C= -u -U= -e -n -y -W= -p -F= -t -T -N -x= -X< -S= -i -E -Z -b -w -B -I= -a -d --normal --brief --report-identical-files --context? --unified? --ed --rcs --side-by-side --width= --left-column --suppress-common-lines --show-c-function --show-function-line= --label= --expand-tabs --initial-tab --tabsize= --no-dereference --new-file --unidirectional-new-file --ignore-file-name-case --exclude= --exclude-from< --starting-file= --ignore-case --ignore-tab-expansion --ignore-trailing-space --ignore-space-change --ignore-all-space --ignore-blank-lines --ignore-matching-lines= --text --strip-trailing-cr --minimal --horizon-lines= --speed-large-files --color?", helps), most: 2}},
	"dirname":   {grammar: grammar{flags: flagsOf("-z --zero", helps), most: many}, words: true},
	"du":        {grammar: grammar{flags: flagsOf("-0 -a -b -B= -c -d= -D -h -H -k -l -L -m -P -s -S -t= -x -X< --null --all --apparent-size --block-size= --bytes --total --dereference-args --max-depth= --human-readable --inodes --count-links --dereference --no-dereference --separate-dirs --si --summarize --threshold= --time? --time-style= --exclude-from< --exclude= --one-file-system", helps), most: many, still: true}, here: true},
	"echo":      {grammar: grammar{literal: true, most: many, fixed: true}, words: true},
	"false":     {grammar: grammar{fixed: true}},
	"fd":        {grammar: grammar{flags: flagsOf("-H -I -u -s -i -g -F -a -L -p -0 -1 -q -d= -E= -t= -e= -S= -c= --hidden --no-ignore --no-ignore-vcs --unrestricted --case-sensitive --ignore-case --glob --regex --fixed-strings --absolute-path --follow --full-path --print0 --quiet --max-depth= --min-depth= --exact-depth= --exclude= --type= --extension= --size= --changed-within= --changed-before= --max-results= --color= --and= --prune --one-file-system --show-errors", helps), most: many}, here: true},
	"file":      {grammar: grammar{flags: flagsOf("-b -i -k -L -h -r -N -0 -F= --brief --mime --mime-type --mime-encoding --keep-going --dereference --no-dereference --raw --no-pad --print0 --separator= --extension", helps), most: many}},
	"find":      {grammar: grammar{style: expression, flags: flagsOf("-H -L -P -name= -iname= -path= -ipath= -wholename= -iwholename= -regex= -iregex= -regextype= -lname= -ilname= -type= -xtype= -size= -links= -inum= -samefile< -newer< -anewer< -cnewer< -newermt= -mtime= -mmin= -atime= -amin= -ctime= -cmin= -used= -user= -group= -uid= -gid= -nouser -nogroup -perm= -empty -readable -writable -executable -fstype= -maxdepth= -mindepth= -depth -mount -xdev -daystart -follow -noleaf -ignore_readdir_race -noignore_readdir_race -warn -nowarn -prune -quit -print -print0 -printf= -ls -true -false -not -and -or -a -o -help -version", helps), most: many}, here: true},
	"fold":      {grammar: grammar{flags: flagsOf("-b -s -w= --bytes --spaces --width=", helps), most: many}},
	"head":      {grammar: grammar{flags: flagsOf("-c= -n= -q -v -z -# --bytes= --lines= --quiet --silent --verbose --zero-terminated", helps), most: many, still: true}},
	"hexdump":   {grammar: grammar{flags: flagsOf("-b -c -C -d -o -x -v -e= -n= -s= --one-byte-octal --one-byte-char --canonical --two-bytes-decimal --two-bytes-octal --two-bytes-hex --no-squeezing --format= --length= --skip=", helps), most: many}},
	"id":        {grammar: grammar{flags: flagsOf("-a -g -G -n -r -u -z -Z --group --groups --name --real --user --zero --context", helps), most: many}, words: true},
	"join":      {grammar: grammar{flags: flagsOf("-a= -e= -i -j= -o= -t= -v= -1= -2= -z --ignore-case --check-order --nocheck-order --header --zero-terminated", helps), most: 2}},
	"ls":        {grammar: grammar{flags: flagsOf("-a -A -b -B -c -C -d -D -f -F -g -G -h -H -i -I= -k -l -L -m -n -N -o -p -q -Q -r -R -s -S -t -T= -u -U -v -w= -x -X -Z -1 --all --almost-all --author --escape --block-size= --ignore-backups --color? --classify? --directory --dired --file-type --format= --full-time --group-directories-first --no-group --human-readable --si --dereference-command-line --dereference-command-line-symlink-to-dir --hide= --hyperlink? --indicator-style= --inode --ignore= --kibibytes --dereference --numeric-uid-gid --literal --hide-control-chars --show-control-chars --quote-name --quoting-style= --reverse --recursive --size --sort= --time= --time-style= --tabsize= --width= --context --zero", helps), most: many, still: true}, here: true},
	"md5sum":    {grammar: grammar{flags: flagsOf(hashes), most: many}},
	"nl":        {grammar: grammar{flags: flagsOf("-b= -d= -f= -h= -i= -l= -n= -p -s= -v= -w= --body-numbering= --section-delimiter= --footer-numbering= --header-numbering= --line-increment= --join-blank-lines= --number-format= --no-renumber --number-separator= --starting-line-number= --number-width=", helps), most: many, still: true}},
	"od":        {grammar: grammar{flags: flagsOf("-A= -j= -N= -t= -v -w? -a -b -c -d -f -i -l -o -s -x --address-radix= --endian= --skip-bytes= --read-bytes= --strings? --format= --output-duplicates --width? --traditional", helps), most: many}},
	"paste":     {grammar: grammar{flags: flagsOf("-d= -s -z --delimiters= --serial --zero-terminated", helps), most: many}},
	"printf":    {grammar: grammar{flags: flagsOf(), most: many, fixed: true}, words: true, also: onlyPrints},
	"pwd":       {grammar: grammar{flags: flagsOf("-L -P"), fixed: true}},
	"readlink":  {grammar: grammar{flags: flagsOf("-f -e -m -n -q -s -v -z --canonicalize --canonicalize-existing --canonicalize-missing --no-newline --quiet --silent --verbose --zero", helps), most: many}},
	"realpath":  {grammar: grammar{flags: flagsOf("-e -m -L -P -q -s -z --canonicalize-existing --canonicalize-missing --logical --physical --quiet --relative-to< --relative-base< --strip --no-symlinks --zero", helps), most: many}},
	"rev":       {grammar: grammar{flags: flagsOf("-0 --zero", helps), most: many}},
	"rg":        {grammar: grammar{flags: flagsOf("-i -s -S -v -w -x -c -l -n -N -H -I -o -q -u -U -P -F -a -p -0 -. -b -e= -f< -g= -t= -T= -A= -B= -C= -m= -M= -d= -r= -E= --ignore-case --case-sensitive --smart-case --invert-match --word-regexp --line-regexp --count --count-matches --files-with-matches --files-without-match --line-number --no-line-number --with-filename --no-filename --only-matching --quiet --unrestricted --multiline --multiline-dotall --pcre2 --fixed-strings --text --pretty --null --hidden --byte-offset --column --no-column --regexp= --file< --glob= --iglob= --glob-case-insensitive --type= --type-not= --type-list --after-context= --before-context= --context= --max-count= --max-columns= --max-columns-preview --max-depth= --maxdepth= --max-filesize= --replace= --encoding= --color= --colors= --heading --no-heading --files --json --stats --sort= --sortr= --no-ignore --no-ignore-dot --no-ignore-exclude --no-ignore-global --no-ignore-parent --no-ignore-vcs --no-require-git --ignore-file< --no-config --no-messages --no-ignore-messages --passthru --trim --vimgrep --crlf --null-data --binary --one-file-system --path-separator= --context-separator= --engine= --include-zero --line-buffered", helps), most: many}, here: true},
	"seq":       {grammar: grammar{flags: flagsOf("-# -f= -s= -w --format= --separator= --equal-width", helps), most: 3, fixed: true}, words: true},
	"sha1sum":   {grammar: grammar{flags: flagsOf(hashes), most: many}},
	"sha256sum": {grammar: grammar{flags: flagsOf(hashes), most: many}},
	"sha512sum": {grammar: grammar{flags: flagsOf(hashes), most: many}},
	"sleep":     {grammar: grammar{most: many, fixed: true}, words: true},
	"sort":      {grammar: grammar{flags: flagsOf("-b -d -f -g -h -i -M -n -R -r -V -c -C -k= -m -s -t= -u -z --ignore-leading-blanks --dictionary-order --ignore-case --general-numeric-sort --human-numeric-sort --ignore-nonprinting --month-sort --numeric-sort --random-sort --reverse --version-sort --sort= --check? --key= --merge --stable --field-separator= --unique --zero-terminated --debug", helps), most: many}},
	"stat":      {grammar: grammar{flags: flagsOf("-L -f -t -c= --dereference --file-system --terse --format= --printf= --cached=", helps), most: many, still: true}},
	"strings":   {grammar: grammar{flags: flagsOf("-a -f -w -n= -t= -e= -s= -o -# --all --print-file-name --include-all-whitespace --bytes= --radix= --encoding= --output-separator=", helps), most: many}, also: noFlagFiles},
	"tac":       {grammar: grammar{flags: flagsOf("-b -r -s= --before --regex --separator=", helps), most: many, still: true}},
	"tail":      {grammar: grammar{flags: flagsOf("-c= -n= -q -v -z -f -F -s= -# --bytes= --lines= --follow? --retry --sleep-interval= --pid= --quiet --silent --verbose --zero-terminated", helps), most: many, still: true}},
	"test":      {grammar: grammar{style: expression, flags: flagsOf("-b -c -d -e -f -g -h -k -L -p -r -s -S -u -w -x -O -G -N -z -n -nt -ot -ef -eq -ne -lt -le -gt -ge -a -o"), most: many, fixed: true}},
	"tr":        {grammar: grammar{flags: flagsOf("-c -C -d -s -t --complement --delete --squeeze-repeats --truncate-set1", helps), most: 2, fixed: true}, words: true},
	"tree":      {grammar: grammar{style: separate, flags: flagsOf("-a -d -l -f -x -p -s -h -u -g -D -F -q -N -Q -v -t -c -U -r -i -A -S -n -C -J -X -L= -P= -I= --gitignore --noreport --dirsfirst --filesfirst --prune --matchdirs --ignore-case --du --si --inodes --device --metafirst", helps), most: many}, here: true},
	"true":      {grammar: grammar{fixed: true}},
	"type":      {grammar: grammar{flags: flagsOf("-a -f -p -P -t"), most: many, fixed: true}, words: true},
	"uname":     {grammar: grammar{flags: flagsOf("-a -s -n -r -v -m -p -i -o --all --kernel-name --nodename --kernel-release --kernel-version --machine --processor --hardware-platform --operating-system", helps)}},
	"uniq":      {grammar: grammar{flags: flagsOf("-c -d -D -i -u -z -f= -s= -w= --count --repeated --all-repeated? --group? --ignore-case --unique --zero-terminated --skip-fields= --skip-chars= --check-chars=", helps), most: 1}},
	"wc":        {grammar: grammar{flags: flagsOf("-c -m -l -L -w --bytes --chars --lines --max-line-length --words --total=", helps), most: many, still: true}},
	"which":     {grammar: grammar{flags: flagsOf("-a --all", helps), most: many, fixed: true}, words: true},
	"whoami":    {grammar: grammar{flags: flagsOf(helps)}},
	"gofmt":     {grammar: grammar{style: expression, flags: flagsOf(gofmtShows), most: many}},
	"grep":      {grammar: grammar{flags: flagsOf(greps), most: many, still: true}, here: true},
	"egrep":     {grammar: grammar{flags: flagsOf(greps), most: many, still: true}, here: true},
	"fgrep":     {grammar: grammar{flags: flagsOf(greps), most: many, still: true}, here: true},
}

const git = "git"

// gitReaders are the commands of git that change nothing, as long as the
// repository is trusted: its configuration names programs that they run.
var gitReaders = map[string]reader{
	"blame":      gitReader("-b -c -l -s -t -f -n -e -w -p -M? -C? -L= --root --line-porcelain --porcelain --show-name --show-number --show-email --since= --date= --abbrev= --first-parent --reverse --ignore-rev= --ignore-revs-file<"),
	"cat-file":   gitReader("-t -s -e -p"),
	"describe":   gitReader("--tags --all --long --always --dirty? --abbrev= --match= --exclude= --contains --exact-match --first-parent --candidates="),
	"diff":       gitReader(gitDiffs, "--cached --staged --merge-base"),
	"grep":       gitReader("-i -I -w -v -h -H -E -G -P -F -n -l -L -c -o -q -a -p -W -r -z -# -A= -B= -C= -m= -e= -f< --and --or --not --all-match --cached --untracked --recurse-submodules --heading --break --column --line-number --count --files-with-matches --name-only --files-without-match --ignore-case --word-regexp --invert-match --extended-regexp --fixed-strings --perl-regexp --only-matching --quiet --max-depth= --max-count= --context= --after-context= --before-context= --show-function --function-context --text --color? --no-color"),
	"log":        gitReader(gitLogs),
	"ls-files":   gitReader("-c -d -m -o -i -s -u -k -t -v -z -x= --cached --deleted --modified --others --ignored --stage --unmerged --killed --exclude= --exclude-standard --directory --no-empty-directory --error-unmatch --full-name --abbrev? --format= --deduplicate --recurse-submodules --eol"),
	"ls-tree":    gitReader("-d -r -t -l -z --long --name-only --name-status --object-only --full-name --full-tree --abbrev? --format="),
	"merge-base": gitReader("-a --all --octopus --independent --is-ancestor --fork-point"),
	"name-rev":   gitReader("--tags --all --name-only --refs= --exclude= --always --no-undefined"),
	"rev-list":   gitReader(gitRevisions, "--count --objects --timestamp"),
	"rev-parse":  gitReader("-q --quiet --verify --short? --abbrev-ref? --symbolic --symbolic-full-name --all --branches? --tags? --remotes? --show-toplevel --show-prefix --show-cdup --show-superproject-working-tree --git-dir --absolute-git-dir --git-common-dir --is-inside-work-tree --is-inside-git-dir --is-bare-repository --is-shallow-repository"),
	"shortlog":   gitReader(gitRevisions, "-n -s -e -c --numbered --summary --email --group= -w?"),
	"show":       gitReader(gitLogs),
	"status":     gitReader("-s -b -v -z -u? --short --branch --porcelain? --long --verbose --show-stash --untracked-files? --ignored? --ignore-submodules? --renames --no-renames --find-renames? --ahead-behind --no-ahead-behind --column? --no-column"),
}

func gitReader(flags ...string) reader {
	return reader{flags: flagsOf(flags...), most: many, here: true, also: noSignatures}
}

// noSignatures refuses the formats that have git run gpg.
func noSignatures(s said) bool {
	return !slices.ContainsFunc(s.values, func(v string) bool { return strings.Contains(v, "%G") })
}

// onlyFormats holds date to showing it: any other operand sets the clock.
func onlyFormats(s said) bool {
	return !slices.ContainsFunc(s.operands, func(w word) bool { return !strings.HasPrefix(w.text, "+") })
}

// conversion is a part of a format that prints. %n is none: it writes to the
// variable its argument names, for which the shell evaluates the argument.
var conversion = regexp.MustCompile(`%(%|[-+ #0]*[0-9]{0,4}(\.[0-9]{0,4})?[sbcdiouxXeEfFgGq])`)

func onlyPrints(s said) bool {
	return len(s.operands) > 0 && !strings.Contains(conversion.ReplaceAllLiteralString(s.operands[0].text, ""), "%")
}

// noFlagFiles refuses the operands that binutils reads more flags from.
func noFlagFiles(s said) bool {
	return !slices.ContainsFunc(s.operands, func(w word) bool { return strings.HasPrefix(w.text, "@") || w.glob == 0 })
}
