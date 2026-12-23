package main

import "regexp"

// named is the forms a literal takes that names a fact wherever it stands: a
// bus name, a variable, a path, a media type, an icon, a program. A word such
// as "none" has none of them, since it names another thing in another place.
var named = regexp.MustCompile(`^(?:` +
	`(?:org|com|net|dev|io)(?:\.[A-Za-z0-9_-]+){2,}` + // bus names, interfaces, errors and application ids
	`|/[A-Za-z0-9_.@-]+(?:/[A-Za-z0-9_.@-]+)*/?` + // object paths and file paths
	`|[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+` + // environment variables and DRM properties
	`|(?:application|audio|font|image|inode|message|model|multipart|text|video|x-scheme-handler)/[a-z0-9.+*-]+(?:;[a-z0-9=;-]+)?` +
	`|[a-z][a-z0-9+.-]*://` +
	`|(?:cid|data|file|mailto|tel):` +
	`|[a-z0-9-]+-symbolic` +
	`|lys-[a-z0-9-]+|lysctl` +
	`)$`)
