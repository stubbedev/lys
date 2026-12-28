# Scripts

Use `lysctl` in a script: read what it prints, wait for changes, and tell a
refusal from a failure.

## Read the output

On a terminal `lysctl` prints columns, in colour. In a pipe or a file it prints a
line for each thing with a tab between the fields, without headings or colour:

```sh
lysctl window list | cut -f 3
```

## Read it as JSON

`--json` goes with every command. It prints what the command found, or what is
so after a change. The [reference](/ctl/reference/) lists the fields of each:

```sh
lysctl audio status --json | jq .volume
lysctl audio volume +5 --json | jq .volume
lysctl window list --json | jq -r '.[] | select(.focused) | .title'
lysctl output list --json | jq -r '.[].name'
```

A number is in the unit its name says, such as `length_seconds`. Messages and
errors go to standard error, never between the JSON.

## Follow changes

A `watch` prints how things are, and again whenever they change, until it is
stopped. With `--json` each is one line, so a loop can read them:

```sh
lysctl notification watch --json | while read -r status; do
  jq -r 'if .dnd then "quiet" else "\(.count) unread" end' <<< "$status"
done
```

`lysctl notification incoming` prints each notification as it arrives, and
`lysctl compositor watch` the events of the compositor, all of them or the ones you
name:

```sh
lysctl notification incoming --json | jq -r --unbuffered '"\(.app): \(.summary)"'
lysctl compositor watch submap --snapshot
```

A program that reads from a pipe may keep lines back until it has many. `jq`
passes each on at once with `--unbuffered`.

[A bar module](./keys-and-clicks#in-the-bar) can show what a `watch` prints.

## Check how it ended {#exit-statuses}

| Status | Meaning |
| --- | --- |
| 0 | Done |
| 1 | It failed; standard error says why |
| 2 | The command line is wrong, or it needs an answer that nobody is there to give |
| 3 | The service that does it is not running |
| 4 | You refused or cancelled it, or the service refused it |
| 5 | The service speaks another version of its protocol, as after an update until it is restarted |

So a script can tell a person who said no from a shell that is not there:

```sh
answer=$(lysctl notification ask "Restart now?" --action yes=Restart --action no=Later --timeout 1m)
case $? in
  0) [ "$answer" = yes ] && lysctl session reboot --yes ;;
  3) echo "lys-shell is not running" >&2 ;;
  4) echo "closed, or not answered in a minute" >&2 ;;
  *) exit 1 ;;
esac
```

[`launcher`](/ctl/reference/launcher) with the options of rofi is the exception: it exits as rofi
does, since scripts for rofi count on that.

## Run without questions

A command that asks before it does something has nobody to ask in a script. It
does nothing then and exits with status 2, unless `--yes` answers:

```sh
lysctl notification clear --yes
lysctl session logout --yes
```

A password comes from standard input, with `-` in its place:

```sh
lysctl wifi connect Attic --hidden --passphrase - < key
```

## Turn off colour

Colour is for terminals only. `NO_COLOR`, set to anything, or `TERM=dumb` turns
it off there too:

```sh
NO_COLOR=1 lysctl output list
```
