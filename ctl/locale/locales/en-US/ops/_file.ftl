### lysctl file

file-summary = The trash, drives, network locations, and finding files
file-service-drives = the drive service
file-location-help = A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere.
file-param-password = The password for the server, instead of the one the file manager kept
file-param-file-or-folder = A file or a folder
file-param-drive = The name of a drive, its device, or where it is mounted
file-label-drive = Drive
file-label-mounted-at = Mounted at
file-label-target = Target
file-label-from = From
file-label-trashed = Trashed
file-transferred = { $count ->
    [one] { $count } file to { $to }
   *[other] { $count } files to { $to }
}
file-skipped = { $count ->
    [one] { $count } skipped
   *[other] { $count } skipped
}
file-written = { $size } to { $path }
file-deleted = { $count ->
    [one] deleted { $count } file
   *[other] deleted { $count } files
}
file-error-no-location = { $value } is no location
file-error-find = find { $value }
file-error-part = read a part from 0 on and of up to { $longest } bytes
file-error-too-long = more than { $longest } bytes are left of it; read a part of that length
file-error-is-folder = { $path } is a folder
file-error-read = read { $path }
file-error-not-regular = { $path } is no file with a content of its own
file-error-not-folder = { $path } is no folder
file-error-no-home = there is no home directory
file-error-connect = connect to { $server }
file-error-auth = { $detail }; give the password, or let the file manager keep it
file-error-host-key = { $detail }; connect with the file manager first to trust it
file-error-certificate = { $detail }; connect with the file manager instead to trust it
file-error-limit = the limit { $limit } is not from 1 to { $longest }
file-error-no-drive = no drive is called { $name }
file-error-several-drives = { $count ->
    [one] { $count } drives are called { $name }; name one of them by its device
   *[other] { $count } drives are called { $name }; name one of them by its device
}
file-error-encrypted = { $drive } is encrypted; give its passphrase
file-error-not-removable = { $drive } is no drive to unplug; file unmount unmounts it
file-error-no-shell = the shell, which reaches { $drive }, is not running
file-error-drive-gone = { $drive } is gone
file-error-busy = { $detail } by { $holders }
file-error-no-trashed = no trashed file is called { $name }
file-error-several-trashed = { $count ->
    [one] { $count } trashed files are called { $name }; name one of them by its name in the trash
   *[other] { $count } trashed files are called { $name }; name one of them by its name in the trash
}
file-error-holds-unreachable = { $location } holds files that are not to be reached
file-error-trash-unreachable = the trash holds files that are not to be reached

## search
file-search = Find files by the words in their names
file-search-help = The best match comes first, files used of late before the rest. Caches, build outputs and other drives are left out.
file-search-word = A part of the name, in whatever case
file-search-in = The folder to look in, the home folder unless given
file-search-limit = The most files to list
file-search-hidden = Look at hidden files too
file-search-empty = No file is called that.
file-search-example-1 = find the names with both words

## open
file-open = Open files or links with the app for them
file-open-help = app default tells which app that is, and app openers which others there are.
file-open-target = A file or a link
file-open-app = The id or the name of the app to use
file-open-example-1 = open a picture with another app

## reveal
file-reveal = Show files selected in the file manager

## list
file-list = List a folder, on a server or a phone too
file-list-help = ls does the same for a folder on this computer. { file-location-help }
file-list-location = The folder to list
file-list-empty = The folder is empty.
file-list-example-1 = list a folder on a server
file-list-example-2 = log in with the password in a file

## read
file-read = Print a file, on a server or a phone too
file-read-help = cat does the same for a file on this computer. { ctl-content-help } Of a file longer than { $mebibytes } MiB a part is read, which an offset and a length name; copy takes all of it. { file-location-help }
file-read-location = The file to read
file-read-offset = How many bytes to skip
file-read-length = The most bytes to read, all that is left unless given
file-read-example-1 = print a file on a server
file-read-example-2 = print a part of a file

## write
file-write = Write a text to a file
file-write-help = It takes the place of all that the file held, at once: whoever reads the file gets the old text or the new one. The folders it needs are made.
file-write-text = What to write
file-write-path = The file to write
file-write-confirm = Write { $size } to { $path }, in place of what it holds?
file-write-example-1 = write what another file holds

## copy and move
file-transfer-to = The folder to put them in
file-transfer-existing = What to do when a name is taken
file-transfer-confirm = Replace what has the same name in { $to }?
file-transfer-example-1 = send a file to a server
file-transfer-example-2 = fetch the pictures of a phone
file-copy = Copy files to or from a server, a phone or a drive
file-copy-help = cp does the same between two folders of this computer. Nothing that is there is written over unless what exists is to be replaced. { file-location-help }
file-move = Move files to or from a server, a phone or a drive
file-move-help = mv does the same between two folders of this computer. What cannot be renamed is copied whole before the original is removed. Nothing that is there is written over unless what exists is to be replaced. { file-location-help }

## trash
file-trash = Put files in the trash
file-trash-help = Each goes to the trash of the drive it is on, and restore brings it back.

## list-trash
file-list-trash = List what is in the trash of every drive
file-list-trash-empty = The trash is empty.

## restore
file-restore = Put files from the trash back where they were
file-restore-help = Nothing that is there by now is written over.
file-restore-file = Its name in the trash, as list-trash shows it, or the path it had

## empty-trash
file-empty-trash = Delete everything in the trash for good
file-empty-trash-confirm = Delete everything in the trash for good?

## list-drives
file-list-drives = List the drives and phones and mark the mounted ones
file-list-drives-empty = No drive is plugged in.

## mount
file-mount = Mount a drive, unlocking it if it is encrypted
file-mount-passphrase = What unlocks an encrypted drive
file-mount-example-1 = mount a drive by its name
file-mount-example-2 = ask for the passphrase and mount an encrypted one

## unmount
file-unmount = Unmount a drive, which stays plugged in

## eject
file-eject = Unmount a drive and turn it off, to unplug it

## watch
file-watch = Print each drive now and when it is plugged, mounted or gone
