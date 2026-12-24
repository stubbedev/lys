### lysctl config

config-summary = The settings of the desktop
config-service = the config
config-param-path = The setting or the section
config-label-setting = Setting
config-label-value = Value
config-label-set-by = Set by
config-label-section = Section
config-label-what-it-is = What it is
config-not-overridden = not overridden
config-dropped = dropped
config-every-override = Every override
config-error-no-section = no section is called { $name }
config-error-not-set = { $path } is not set
config-error-no-default = { $path } has no default

## list
config-list = List the settings with their values and what set them
config-list-help = A setting is as the desktop ships it ({ $default }), set by the config file ({ $config }), or overridden on top of it ({ $runtime }). API keys and the header values of an AI provider are hidden.
config-list-under = Only the settings of this section
config-list-empty = There are no such settings.

## get
config-get = Print the value of a setting or of a whole section
config-get-help = What it prints, config set takes back.
config-get-example-1 = print where the bar is
config-get-example-2 = print all of the clock's settings

## set
config-set = Override a setting on top of the config file
config-set-help = A setting that holds text takes the value as it is, and any other takes it as YAML. A running shell follows at once.
config-set-value = The value, as get prints it
config-set-example-1 = move the bar
config-set-example-2 = set the section that standard input holds

## reset
config-reset = Drop the override of a setting
config-reset-help = What the config file says applies again, or else the default.
config-reset-path = The setting

## reset-all
config-reset-all = Drop every override
config-reset-all-help = The config file is left as it is.
config-reset-all-confirm = Drop every setting that was changed outside the config file?

## sections
config-sections = List the sections that the settings are in
config-sections-empty = There are no sections.

## default
config-default = Print what a setting is until it is set
config-default-help = Without PATH it is every setting, as a config file that changes nothing.
config-default-example-1 = print where the bar is until it is moved
config-default-example-2 = keep every setting with its default in a file

## schema
config-schema = Print the JSON Schema of the config file
config-schema-help = An editor checks and completes the file with it. The shell keeps a copy beside the file, as schema.json.
