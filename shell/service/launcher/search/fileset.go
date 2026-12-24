package search

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/xdg"
)

// FileOps changes files the way the file manager does: moves and
// copies them into a folder, puts them in the trash, and compresses
// them into an archive beside the first, naming it.
type FileOps interface {
	Move(ctx context.Context, paths []string, dir string) error
	Copy(ctx context.Context, paths []string, dir string) error
	Trash(ctx context.Context, paths []string) error
	Compress(ctx context.Context, paths []string) (archive string, err error)
}

// FileSet is what acts on several files at once, the files a selection
// names or those in the file buffer: Ops changes them (nil offers no
// Move, Copy, Trash or Compress), Send mails them (nil offers no Send by
// Mail), Home resolves a `~/` folder typed.
type FileSet struct {
	Env      Env
	Home     string
	Ops      FileOps
	Send     SendByMail
	SendFile FileSend
}

// acts reports whether the set has anything to do with files.
func (s FileSet) acts() bool { return s.Ops != nil || s.Send != nil || s.SendFile != nil }

// Actions are what can be done with the files at paths: Open With… for
// one file, Move To…, Copy To…, Move to Trash, Compress and Send by Mail.
// A file gone by the time one runs says so.
func (s FileSet) Actions(paths []string) []Action {
	var out []Action
	if len(paths) == 1 && s.Env.FileApps != nil {
		out = append(out, s.Env.openWith(paths[0]))
	}
	if ops := s.Ops; ops != nil {
		out = append(out,
			s.intoFolder(shelllocale.T("launcher-files-move-to"), symbolic.MoveUpRight, paths, ops.Move),
			s.intoFolder(shelllocale.T("launcher-files-copy-to"), symbolic.Copy, paths, ops.Copy),
			Action{Title: shelllocale.T("launcher-files-trash"), Icon: symbolic.Delete, Run: func(ctx context.Context) Outcome {
				if gone := anyGone(paths); gone != nil {
					return gone
				}
				if err := ops.Trash(ctx, paths); err != nil {
					return failed(shelllocale.T("launcher-files-trash"), err)
				}
				return Close{}
			}},
			Action{Title: shelllocale.T("launcher-files-compress"), Icon: symbolic.FileArchive, Run: func(ctx context.Context) Outcome {
				if gone := anyGone(paths); gone != nil {
					return gone
				}
				if _, err := ops.Compress(ctx, paths); err != nil {
					return failed(shelllocale.T("launcher-files-compress"), err)
				}
				return Close{}
			}},
		)
	}
	if s.Send != nil {
		out = append(out, s.Send(paths))
	}
	if s.SendFile != nil && len(paths) == 1 {
		out = append(out, s.SendFile(paths[0]))
	}
	return out
}

// intoFolder is title: a level asking for the folder paths go into, by
// do, on Enter.
func (s FileSet) intoFolder(title, icon string, paths []string, do func(context.Context, []string, string) error) Action {
	return Action{Title: title, Icon: icon, Run: func(context.Context) Outcome {
		if gone := anyGone(paths); gone != nil {
			return gone
		}
		return Push{Level: &Level{
			Title: title, Placeholder: shelllocale.T("launcher-files-folder-placeholder"), SubmitTitle: title,
			Submit: func(ctx context.Context, text string) Outcome {
				dir := filepath.Clean(xdg.ExpandHome(strings.TrimSpace(text), s.Home))
				if info, err := os.Stat(dir); err != nil || !info.IsDir() || !filepath.IsAbs(dir) {
					return Stay{Message: shelllocale.T("launcher-files-no-folder", i18n.Str("path", text))}
				}
				if gone := anyGone(paths); gone != nil {
					return gone
				}
				if err := do(ctx, paths, dir); err != nil {
					return failed(title, err)
				}
				return Close{}
			},
		}}
	}}
}

// anyGone says the first of paths that left the disk; nil while all are
// there.
func anyGone(paths []string) Outcome {
	for _, p := range paths {
		if gone := pathGone(p); gone != nil {
			return gone
		}
	}
	return nil
}
