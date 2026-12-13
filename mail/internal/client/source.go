package client

import (
	"cmp"
	"slices"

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
	sideAccount
	sideFolder
)

type sideRow struct {
	kind    sideKind
	account mailapi.Account
	folder  mailapi.Folder
	unread  uint32
}

func (r sideRow) source() Source {
	switch r.kind {
	case sideUnified:
		return Unified()
	case sideAccount:
		return FolderOf(r.account.ID, mailapi.Inbox)
	default:
		return FolderOf(r.account.ID, r.folder.Name)
	}
}

var roleOrder = []string{"inbox", "drafts", "sent", "archive", "junk", "trash"}

func roleRank(role string) int {
	if i := slices.Index(roleOrder, role); i >= 0 {
		return i
	}
	return len(roleOrder)
}

func folderOrder(a, b mailapi.Folder) int {
	return cmp.Or(cmp.Compare(roleRank(a.Role), roleRank(b.Role)), cmp.Compare(a.Name, b.Name))
}

func sideRows(accounts []mailapi.Account, folders map[string][]mailapi.Folder) []sideRow {
	rows := make([]sideRow, 0, 1+len(accounts)*8)
	rows = append(rows, sideRow{kind: sideUnified})
	for _, a := range accounts {
		account := sideRow{kind: sideAccount, account: a}
		own := slices.SortedFunc(slices.Values(folders[a.ID]), folderOrder)
		at := len(rows)
		rows = append(rows, account)
		for _, f := range own {
			if f.Name == mailapi.Inbox {
				rows[at].unread = f.Unread
				rows[0].unread += f.Unread
				continue
			}
			rows = append(rows, sideRow{kind: sideFolder, account: a, folder: f, unread: f.Unread})
		}
	}
	return rows
}

func rowOf(rows []sideRow, s Source) int {
	return slices.IndexFunc(rows, func(r sideRow) bool { return r.source() == s })
}
