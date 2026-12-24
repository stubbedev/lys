### lysctl app

app-summary = The installed apps, and which of them opens what
app-param-app = The id or the name of an app, as list shows them
app-param-type = A type such as image/png, a file name's ending such as .png, or a link's beginning such as https:
app-label-comment = Comment
app-label-command = Command
app-label-opens = Opens
app-label-action = Action
app-no-opener = no app opens { $type }
app-error-action-and-target = an action opens no files: give a target or an action, not both
app-error-reach-portal = reach the portal, which keeps defaults of its own
app-error-unknown-ending = no type of file is known to end in { $ending }
app-error-not-type = { $value } is not a type such as image/png, .png or https:

## list
app-list = List the apps
app-list-all = List the apps that menus leave out too
app-list-empty = There are no apps.

## show
app-show = Show an app, its command and its actions

## start
app-start = Start an app, on files or links if any are given
app-start-help = The app outlives the terminal it is started from.
app-start-example-1 = open a link in Firefox
app-start-example-2 = start it with one of the actions show lists
app-start-target = A file or a link to open
app-start-action = One of the actions of the app

## run
app-run = Run a command that outlives the terminal
app-run-help = The command runs without a shell and without input or output, in the current directory. Put -- before one that has options of its own.
app-run-example-1 = play a file until mpv is closed
app-run-example-2 = run a line of shell
app-run-command = The program, then its arguments

## openers
app-openers = List the apps that open a type and mark the default
app-openers-example-1 = list what opens a PDF document
app-openers-empty = No app opens this type.

## default
app-default = Print or set the app that opens a type
app-default-help = Without APP the default is printed.
app-default-example-1 = print what opens a PDF document
app-default-example-2 = open links in Firefox
app-default-app = The id or the name of the app to use from now on

## reset-default
app-reset-default = Let the system choose the app that opens a type again
