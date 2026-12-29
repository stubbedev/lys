package client

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
)

type Source struct {
	account, folder, search string
}

func Unified() Source { return Source{} }

func FolderOf(account, folder string) Source { return Source{account: account, folder: folder} }

func Search(terms string) Source { return Source{search: terms} }

func (s Source) Unified() bool { return s.account == "" && s.search == "" }

func (s Source) Terms() (string, bool) { return s.search, s.search != "" }

func (s Source) Account() string { return s.account }

func (s Source) Folder() string { return s.folder }

type sideKind uint8

const (
	sideUnified sideKind = iota
	sideInbox
	sideFolder
)

// sideRow is a place in the sidebar. The inbox of an account is the first of its
// folders and stays when the others are folded away.
type sideRow struct {
	kind    sideKind
	src     Source
	account mailapi.Account
	folder  mailapi.Folder
	leaf    string
	depth   int
	unread  uint32
}

type folderRole struct {
	role       mailapi.Role
	icon, name string
}

var folderRoles = []folderRole{
	{mailapi.RoleInbox, symbolic.Mail, "mail-folder-inbox"},
	{mailapi.RoleDrafts, symbolic.Pencil, "mail-folder-drafts"},
	{mailapi.RoleSent, symbolic.Send, "mail-folder-sent"},
	{mailapi.RoleArchive, archiveIcon, "mail-folder-archive"},
	{mailapi.RoleJunk, symbolic.AlertTriangle, "mail-folder-junk"},
	{mailapi.RoleTrash, symbolic.Delete, "mail-folder-trash"},
}

func roleRank(role mailapi.Role) int {
	if i := slices.IndexFunc(folderRoles, func(r folderRole) bool { return r.role == role }); i >= 0 {
		return i
	}
	return len(folderRoles)
}

func roleOf(role mailapi.Role) (folderRole, bool) {
	if i := roleRank(role); i < len(folderRoles) {
		return folderRoles[i], true
	}
	return folderRole{}, false
}

func folderOrder(a, b mailapi.Folder) int {
	return cmp.Or(cmp.Compare(roleRank(a.Role), roleRank(b.Role)), cmp.Compare(outsideNamespace(a), outsideNamespace(b)), cmp.Compare(a.Name, b.Name))
}

func parentOf(f mailapi.Folder, own []mailapi.Folder) (mailapi.Folder, bool) {
	var parent mailapi.Folder
	found := false
	for _, p := range own {
		if f.Delim != "" && p.Delim == f.Delim && strings.HasPrefix(f.Name, p.Name+f.Delim) && len(p.Name) > len(parent.Name) {
			parent, found = p, true
		}
	}
	return parent, found
}

type folderTree struct {
	roots    []mailapi.Folder
	children map[string][]mailapi.Folder
	leaves   map[string]string
}

// outsideNamespace is a top folder's name without the server's own
// namespace before it, the bracketed first level Gmail keeps its
// folders under ([Gmail]/Starred), which no one made.
func outsideNamespace(f mailapi.Folder) string {
	if f.Delim == "" || !strings.HasPrefix(f.Name, "[") {
		return f.Name
	}
	space, rest, ok := strings.Cut(f.Name, f.Delim)
	if !ok || !strings.HasSuffix(space, "]") || rest == "" {
		return f.Name
	}
	return rest
}

func nest(own []mailapi.Folder) folderTree {
	t := folderTree{children: map[string][]mailapi.Folder{}, leaves: make(map[string]string, len(own))}
	for _, f := range slices.SortedFunc(slices.Values(own), folderOrder) {
		p, ok := parentOf(f, own)
		if !ok {
			t.leaves[f.Name] = outsideNamespace(f)
			t.roots = append(t.roots, f)
			continue
		}
		t.leaves[f.Name] = strings.TrimPrefix(f.Name, p.Name+f.Delim)
		if p.Name == mailapi.Inbox {
			t.roots = append(t.roots, f)
			continue
		}
		t.children[p.Name] = append(t.children[p.Name], f)
	}
	return t
}

func sideRows(accounts []mailapi.Account, folders map[string][]mailapi.Folder, folded map[string]bool) []sideRow {
	rows := make([]sideRow, 0, 1+len(accounts)*8)
	rows = append(rows, sideRow{kind: sideUnified, src: Unified()})
	for _, a := range accounts {
		tree := nest(folders[a.ID])
		at := len(rows)
		rows = append(rows, sideRow{kind: sideInbox, src: FolderOf(a.ID, mailapi.Inbox), account: a, folder: mailapi.Folder{Name: mailapi.Inbox, Role: mailapi.RoleInbox}})
		var add func(f mailapi.Folder, depth int)
		add = func(f mailapi.Folder, depth int) {
			if folded[a.ID] {
				return
			}
			rows = append(rows, sideRow{kind: sideFolder, src: FolderOf(a.ID, f.Name), account: a, folder: f, leaf: tree.leaves[f.Name], depth: depth, unread: f.Unread})
			for _, c := range tree.children[f.Name] {
				add(c, depth+1)
			}
		}
		for _, f := range tree.roots {
			if f.Name == mailapi.Inbox {
				rows[at].unread = f.Unread
				rows[0].unread += f.Unread
				continue
			}
			add(f, 0)
		}
	}
	return rows
}

func rowOf(rows []sideRow, s Source) int {
	return slices.IndexFunc(rows, func(r sideRow) bool { return r.src == s })
}
