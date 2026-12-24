### lysctl launcher

launcher-summary = The launcher: search, run and pick from a menu
launcher-service = the launcher
launcher-compat-help = It takes the options of { $program } too, each with one dash: -show search opens the launcher, -show drun a mode of it, -dmenu picks one of the lines of standard input, and -help lists them all. The exit status is then that of { $program }. A link to lysctl that is called { $program } takes them alone.
launcher-label-subtitle = Subtitle
launcher-label-section = Section
launcher-label-launched = Launched

## search
launcher-search = List what the launcher finds, the best first
launcher-search-help = It lists what the launcher shows for the same text, but for passwords and what the clipboard holds. A row without an ID is an answer, and nothing to run.
launcher-search-example-1 = show the best match
launcher-search-example-2 = calculate
launcher-search-text = What to search for
launcher-search-limit = How many rows to list
launcher-search-empty = Nothing was found.

## run
launcher-run = Do what Enter does to a row of the launcher
launcher-run-help = The launcher opens only for a row that asks for more, as shutting down does.
launcher-run-example-1 = start an app
launcher-run-example-2 = suspend
launcher-run-row = The ID of a row, as search shows it, or a { $scheme }: link

## history
launcher-history = List what was launched in a mode, the last first
launcher-history-mode = The mode, as drun for apps, run for commands or ssh for hosts
launcher-history-empty = Nothing was launched.

## clear
launcher-clear = Forget what was launched, and what searches learned from it
launcher-clear-confirm = Forget every launch, and the order that the launcher learned from them, for good?
