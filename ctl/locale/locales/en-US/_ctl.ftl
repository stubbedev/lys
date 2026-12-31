### lysctl and lys-mcp: what every command says

ctl-summary = Control the lys desktop

## Help
ctl-title-usage = Usage:
ctl-title-arguments = Arguments
ctl-title-options = Options
ctl-title-commands = Commands
ctl-title-examples = Examples
ctl-title-more = More
ctl-title-exit-status = Exit status
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Media and capture
ctl-area-system = System
ctl-area-apps = Apps
ctl-option-json = Print the result as JSON, a watch as one line for each value
ctl-option-help = Show how to use the command
ctl-option-version = Print the version
ctl-option-yes = Do it without asking
ctl-command-help = Show how to use a command
ctl-command-completion = Print the completions of a shell
ctl-command-man = Print the manual page
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } when left out)
ctl-param-secret = { $help } ({ $stdin } asks for it, or reads standard input)
ctl-param-stdin = { $help } ({ $stdin } reads standard input)
ctl-exit-done = done
ctl-exit-failed = failed
ctl-exit-misused = the command line is wrong
ctl-exit-not-running = the service is not running
ctl-exit-refused = refused or cancelled
ctl-exit-other-version = the service speaks another version of its protocol
ctl-run-help = Run '{ $command }' for how to use it.
ctl-version = { $program } version { $version }
ctl-man-section = User Commands
ctl-man-name = Name
ctl-man-synopsis = Synopsis
ctl-effect-read = It changes nothing.
ctl-effect-write = It changes what can be changed back.
ctl-effect-destructive = What it does cannot be undone.
ctl-effect-undoes = The command it prints takes it back.
ctl-effect-undoes-sometimes = What it does cannot be undone, unless it prints the command that takes it back.
ctl-effect-confirms = It may ask first, and { $flag } answers yes.
ctl-content-help = It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text.

## Questions
ctl-confirm-choices = [y/N]
ctl-confirm-yes-short = y
ctl-confirm-yes = yes
ctl-enter-secret = { $what }:
ctl-secret-value = the value

## Results
ctl-yes = yes
ctl-no = no

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } is not running
ctl-error-not-running-provided = { $service } is not running ({ $provider } provides it)
ctl-error-timeout = { $service } did not answer in time
ctl-error-missing = { $name } is missing
ctl-error-no-parameter = there is no parameter { $name }
ctl-error-not-one-of = { $value } is not one of { $values }
ctl-error-not-duration = { $value } is not a duration such as 30s or 5m
ctl-error-not-utf8 = it is not UTF-8 text
ctl-error-not-boolean = { $value } is neither true nor false
ctl-error-not-number = { $value } is not a number
ctl-error-not-natural = { $value } is not a whole number from 0 to { $largest }
ctl-error-not-integer = { $value } is not a whole number
ctl-error-not-array = { $name }: { $value } is not an array
ctl-error-not-json-type = { $name }: { $value } is not a JSON { $type }
ctl-error-not-level = { $value } is neither a level from 0 to 100 nor a step such as +5 or -10
ctl-error-empty = it is empty
ctl-error-no-path = "" is no path
ctl-error-find-file = find the file { $value }
ctl-error-unknown-account = unknown account: { $name }
ctl-error-unknown-folder = unknown folder: { $name }
ctl-error-unknown-app = unknown app: { $name }
ctl-error-unknown-path = unknown path: { $name }
ctl-error-unknown-launcher-row = unknown launcher row: { $name }
ctl-error-write-json = write the result as JSON
ctl-error-write-result = write the result
ctl-error-nobody-to-ask = { $question } There is nobody to ask; { $flag } says yes
ctl-error-read-answer = read the answer
ctl-error-cancelled = cancelled
ctl-error-secret-on-command-line = { $name }: a command line is no place for a secret; give { $stdin } to be asked for it, or to read it from standard input
ctl-error-stdin-taken = { $name }: standard input was read for another value already
ctl-error-read-stdin = { $name }: read standard input
ctl-error-too-many = { $value } is one argument too many
ctl-error-no-command = there is no command { $command }
ctl-error-no-command-near = there is no command { $command }; did you mean { $near }?
ctl-error-flag-value = invalid argument { $value } for "{ $flag }" flag
ctl-error-no-flag = unknown flag: { $flag }
ctl-error-flag-needs-value = flag needs an argument: { $flag }
ctl-error-flag-syntax = bad flag syntax: { $flag }
ctl-error-shell = SHELL is one of { $shells }
ctl-error-write-completions = write the { $shell } completions
ctl-error-write-manual = write the manual page
ctl-error-read-terminal = read the settings of the terminal
ctl-error-hide-typing = keep the terminal from showing what is typed
ctl-error-show-typing = let the terminal show what is typed again
ctl-error-not-connected = this program is not connected to the bus
ctl-error-close-bus = close the connection to the bus

## Services
ctl-service-compositor = the compositor
ctl-service-shell = the shell

## What several nouns share
ctl-on = on
ctl-off = off
ctl-workspace-help = A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before.
ctl-toward-output = its name, a direction from the focused one, or next
ctl-error-no-focused-output = no output has the focus
ctl-error-no-output-called = no output is called { $name }
ctl-error-any-window = this can land on any window, and one that is not to be reached is open
ctl-error-no-app-called = no app is called { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } apps are called { $name }; name one of them by its id
    }
ctl-to-undo = to undo:
ctl-undo = Take a change back
ctl-undo-help = A change can be taken back once, and for as long as { $program } runs.
ctl-undo-change = What the change printed
ctl-edit-clear = A part to have nothing in; can be given again
ctl-error-edit-nothing = there is nothing to change: say what is to be another, or what to clear
ctl-error-edit-both = { $part } is both given and to be cleared
ctl-error-edit-empty = { $part } is given as nothing: clear it with { $flag }
ctl-param-account = The name, the address or the id of an account
ctl-error-no-account-called = no account is called { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } accounts are called { $name }; name one of them by its id
    }
ctl-error-connection-gone = the connection { $uuid } is gone

## Labels that many results have
ctl-label-name = Name
ctl-label-state = State
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Output
ctl-label-app = App
ctl-label-device = Device
ctl-label-size = Size
ctl-label-icon = Icon
ctl-label-kind = Kind
ctl-label-address = Address
ctl-label-workspace = Workspace
ctl-label-volume = Volume
ctl-label-muted = Muted
ctl-label-used = Used
ctl-label-title = Title
ctl-label-profile = Profile
ctl-label-folder = Folder
ctl-label-file = File
ctl-label-path = Path
ctl-label-description = Description
ctl-label-account = Account
ctl-label-layout = Layout
ctl-label-type = Type
ctl-label-status = Status
ctl-label-total = Total
ctl-label-available = Available
ctl-label-modified = Modified
ctl-label-date = Date
ctl-label-automatic = Automatic
ctl-label-port = Port
ctl-label-error = Error
