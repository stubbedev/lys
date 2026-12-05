# shared-mime-info glob table

`globs2` is the glob table `update-mime-database` generates from
shared-mime-info 2.5.1's `freedesktop.org.xml`, copied unchanged from its
`share/mime/globs2`. shared-mime-info is GPL-2.0-or-later
(<https://gitlab.freedesktop.org/xdg/shared-mime-info>); the table is test
data only and is linked into no program.

To update it, copy `share/mime/globs2` of a newer shared-mime-info and run
`go test ./desktop/mime/... ./shell/shell/filebrowser/...`.
