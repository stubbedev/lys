### lysctl icon

icon-summary = The icons of the bar and the menus
icon-service = the icons
icon-installed = installed
icon-import-by-hand = import it by hand
icon-removed = removed
icon-opened = opened
icon-copied = { $count ->
    [one] icon in { $directory }
   *[other] icons in { $directory }
}
icon-every-icon-there = Every icon that the config names is installed.
icon-label-set = Set
icon-label-result = Result
icon-label-prefix = Prefix
icon-label-has = What it has
icon-label-site = Its icons
icon-label-installed-by = Installed by
icon-error-none-installed = no icon was installed: { $failures }
icon-error-name-required = { $path } is a single file, whose icon needs a name

## list
icon-list = List the installed icons
icon-list-help = The icons that match QUERY come best match first.
icon-list-query = Only those whose name matches this, as in the launcher
icon-list-set = Only those of this set
icon-list-example-1 = find an icon to turn things off with
icon-list-example-2 = list the icons that were imported
icon-list-empty = No such icons are installed.

## install
icon-install = Fetch icons of a set
icon-install-help = icon sets lists the sets, with the sites that show their icons.
icon-install-set = The set to fetch them from
icon-install-slug = What the set calls the icon
icon-install-example-1 = install tb-home-symbolic and tb-settings-symbolic

## import
icon-import = Install icons from SVG files of your own
icon-import-help = An icon is called cm-NAME-symbolic. Those of a directory are named after their files, and keep the prefix of a set.
icon-import-path = The SVG file or a directory of them
icon-import-name = What to call the icon of a single file
icon-import-example-1 = install cm-logo-symbolic
icon-import-example-2 = install every icon in a directory
icon-import-empty = There are no SVG files in it.

## remove
icon-remove = Remove installed icons
icon-remove-help = Only those in your own directory: what lys ships stays.
icon-remove-name = The icon, as list shows it
icon-remove-confirm = Remove { $icons }?

## export
icon-export = Copy every installed icon to a directory
icon-export-help = On another machine, icon import takes them from it.
icon-export-directory = Where to copy them, made when it is not there

## setup
icon-setup = Install the icons that lys ships

## sets
icon-sets = List the icon sets to install from
icon-sets-empty = There are no icon sets.

## missing
icon-missing = List the icons that the config names and nobody installed

## sync
icon-sync = Install the icons that the config names and nobody installed
icon-sync-help = For a config that is shared between machines. Imported icons are nowhere to be fetched from; it names those.

## open
icon-open = Open the directory of your icons in the file manager
