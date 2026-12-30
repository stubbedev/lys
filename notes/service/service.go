// Package service keeps the user's notes: it answers what is in them, changes
// them, and keeps up with what other programs do to their files.
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/undolog"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/folder"
	"github.com/stubbedev/lys/notes/history"
	"github.com/stubbedev/lys/notes/home"
	"github.com/stubbedev/lys/notes/index"
	"github.com/stubbedev/lys/notes/notesapi"
)

// Bin is where files go that are deleted.
type Bin interface {
	// Trash puts files in the trash, and gives what brings them back.
	Trash(ctx context.Context, paths []string) (undolog.Step, error)
	// Follow has what was deleted from one folder come back to another.
	Follow(from, to string) error
}

// Homes finds the folder that the notes are in.
type Homes interface {
	// Open is the folder of a choice, home.Usual for the usual one.
	Open(choice string) (home.Home, error)
	// Keep keeps a choice for the next start.
	Keep(choice string) error
}

// Signals are told what changed.
type Signals interface {
	Notes(e notesapi.NotesEvent)
}

// Config is what a Service is made of.
type Config struct {
	// Homes are the folders that the notes can be in, and Home the choice of the
	// one they are in at first.
	Homes   Homes
	Home    string
	Disk    home.Disk
	Index   *index.Index
	History *history.History
	Bin     Bin
	Signals Signals
	Now     func() time.Time
	// After is a channel that gets a value once d passed.
	After func(d time.Duration) <-chan time.Time
	// FirstUndo is where the tokens of changes are counted from, another in each
	// run.
	FirstUndo uint64
	Log       func(error)
}

// spell is how long the edits of a note go on as one: what it held before
// them is a version, and what it held between them is none.
const spell = 10 * time.Minute

// batch is how many notes are read before they are put in the index.
const batch = 500

// Service keeps the notes.
type Service struct {
	cfg     Config
	undoing *undolog.Log[notesapi.Token]
	// here is where the notes are. It is changed with mu held.
	here atomic.Pointer[place]
	// before is the place whose notes were left there, nil for none. An edit that
	// was begun in it is of its notes.
	before *place

	// mu is held by who changes the notes or looks for changes.
	mu sync.Mutex
	// known are the stamps of the notes the index has, and folders what it has
	// of those.
	known   map[notesapi.ID]string
	folders []string
	// written is what was last written to a note here: a file that holds
	// something else has been written by another program.
	written map[notesapi.ID]history.Text
	// moved is where notes went from where there is none now.
	moved map[notesapi.ID]notesapi.ID
	// unread is what was last said of files that cannot be read.
	unread string
}

// place is a folder that the notes are in until left is closed.
type place struct {
	home.Home
	versions *history.History
	left     chan struct{}
}

func (s *Service) placeOf(h home.Home) *place {
	return &place{Home: h, versions: s.cfg.History.In(h.Name), left: make(chan struct{})}
}

// New is the service of the notes in cfg's folder, its index brought up to
// date with them.
func New(ctx context.Context, cfg Config) (*Service, error) {
	known, err := cfg.Index.Stamps(ctx)
	if err != nil {
		return nil, err
	}
	at, err := cfg.Homes.Open(cfg.Home)
	if err != nil {
		return nil, err
	}
	s := &Service{cfg: cfg, undoing: undolog.From[notesapi.Token](cfg.FirstUndo), known: known, written: map[notesapi.ID]history.Text{}, moved: map[notesapi.ID]notesapi.ID{}}
	s.here.Store(s.placeOf(at))
	if err := s.settleMove(ctx); err != nil {
		return nil, err
	}
	if err := s.Refresh(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func retry() backoff.Exponential {
	return backoff.Exponential{Initial: time.Second, Max: time.Minute}
}

// Follow keeps up with the folder until ctx ends, and with the one the notes are
// in after it. One that cannot be watched is tried again.
func (s *Service) Follow(ctx context.Context) {
	for ctx.Err() == nil {
		s.followAt(ctx, s.here.Load())
	}
}

// followAt keeps up with the folder of a place until ctx ends or it was left.
func (s *Service) followAt(ctx context.Context, at *place) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		defer stop()
		select {
		case <-at.left:
		case <-ctx.Done():
		}
	}()
	for failures := 1; ; failures++ {
		err := at.Watch(ctx, func(ids []notesapi.ID) {
			failures = 1
			if err := s.refreshed(ctx, ids); err != nil && ctx.Err() == nil {
				s.cfg.Log(err)
			}
		})
		if ctx.Err() != nil {
			return
		}
		if failures == 1 {
			s.cfg.Log(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.cfg.After(retry().Delay(failures)):
		}
	}
}

// Use has the notes be those in the folder that is chosen by now, and leaves the
// ones there were where they are.
func (s *Service) Use(ctx context.Context, chosen func() string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	to, err := s.cfg.Homes.Open(chosen())
	if err != nil {
		return err
	}
	if to.Name == s.here.Load().Name {
		return nil
	}
	s.enter(ctx, s.placeOf(to))
	return nil
}

// MoveHome takes the notes, and all else that is in their folder, to that of a
// choice, which is kept once all of it is there. Nothing is written to the notes
// meanwhile. It gives where they are.
func (s *Service) MoveHome(ctx context.Context, choice string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := s.here.Load()
	opened, err := s.cfg.Homes.Open(choice)
	if err != nil {
		return "", err
	}
	if opened.Name == from.Name {
		return from.Path(""), nil
	}
	copied, err := home.Copy(ctx, s.cfg.Disk, from.Home, opened)
	if err != nil {
		return "", err
	}
	move := history.Moving{Source: from.Name, Target: opened.Name, Dir: from.Path("")}
	if err := s.cfg.History.Begin(ctx, move); err != nil {
		return "", errors.Join(err, copied.Undo())
	}
	if err := s.cfg.Homes.Keep(choice); err != nil {
		return "", errors.Join(err, s.cfg.History.Forget(context.WithoutCancel(ctx)), copied.Undo())
	}
	to := s.placeOf(opened)
	s.endMove(context.WithoutCancel(ctx), move, to)
	s.settle(ctx, to)
	return to.Path(""), nil
}

// settleMove sees a move through that was cut off, where its choice was kept.
func (s *Service) settleMove(ctx context.Context) error {
	move, begun, err := s.cfg.History.Begun(ctx)
	if err != nil || !begun {
		return err
	}
	if at := s.here.Load(); at.Name == move.Target {
		s.endMove(ctx, move, at)
		return nil
	}
	return s.cfg.History.Forget(ctx)
}

// endMove does what is left once the notes are in another folder. They are,
// whether or not all of it can be done.
func (s *Service) endMove(ctx context.Context, move history.Moving, to *place) {
	for _, err := range []error{
		s.cfg.Bin.Follow(move.Dir, to.Path("")),
		home.Leave(ctx, move.Dir, to.Path("")),
		s.cfg.History.End(ctx, move),
	} {
		if err != nil {
			s.cfg.Log(err)
		}
	}
}

// enter goes on with the notes of another place. What was done to those of the
// one before cannot be undone in it.
func (s *Service) enter(ctx context.Context, to *place) {
	s.undoing.Clear()
	clear(s.written)
	clear(s.moved)
	before := s.here.Load()
	s.settle(ctx, to)
	s.before = before
}

// settle goes on in another place.
func (s *Service) settle(ctx context.Context, to *place) {
	close(s.here.Swap(to).left)
	s.before = nil
	s.folders = nil
	s.catchUp(ctx)
}

// Refresh reads what changed in the folder since it was last looked at.
func (s *Service) Refresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refresh(ctx)
}

// refreshed is Refresh after ids alone were written, or anything for none.
func (s *Service) refreshed(ctx context.Context, ids []notesapi.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refreshThese(ctx, ids)
}

// refreshThese is refresh of some notes alone where it can be: a note that is
// new may be one that moved, and one that is gone may have.
func (s *Service) refreshThese(ctx context.Context, ids []notesapi.ID) error {
	files, there := s.here.Load().Look(ids)
	if len(ids) == 0 || !there {
		return s.refresh(ctx)
	}
	var changed []notesapi.ID
	for id, file := range files {
		switch s.known[id] {
		case "":
			return s.refresh(ctx)
		case file.Stamp:
		default:
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	var event notesapi.NotesEvent
	unread, err := s.take(ctx, changed, files, &event)
	if err != nil {
		return err
	}
	if len(event.Notes) > 0 {
		s.cfg.Signals.Notes(event)
	}
	if unread != nil {
		return s.refresh(ctx)
	}
	return nil
}

// take has the index hold what notes hold now, and event tell of them. unread
// is of those that cannot be read.
func (s *Service) take(ctx context.Context, changed []notesapi.ID, files map[notesapi.ID]folder.File, event *notesapi.NotesEvent) (unread, err error) {
	for _, id := range changed {
		delete(s.moved, id)
	}
	for ids := range slices.Chunk(changed, batch) {
		read, failed := s.read(ctx, ids, files)
		unread = errors.Join(unread, failed)
		if err := s.cfg.Index.Apply(ctx, index.Change{Put: read}); err != nil {
			return nil, err
		}
		for _, n := range read {
			s.known[n.ID] = n.Stamp
			event.Notes = append(event.Notes, n.ID)
		}
	}
	return unread, nil
}

func (s *Service) refresh(ctx context.Context) error {
	now, err := s.here.Load().Scan(ctx)
	if err != nil {
		return err
	}
	var gone, changed []notesapi.ID
	left := map[string]notesapi.ID{}
	for id, stamp := range s.known {
		if _, still := now.Files[id]; !still {
			gone = append(gone, id)
			left[stamp] = id
		}
	}
	var event notesapi.NotesEvent
	for id, file := range now.Files {
		if s.known[id] == file.Stamp {
			continue
		}
		changed = append(changed, id)
		if from, moved := left[file.Stamp]; moved && s.known[id] == "" {
			event.Moved = append(event.Moved, notesapi.Renamed{From: from, To: id})
		}
	}
	otherFolders := s.folders == nil || !slices.Equal(s.folders, now.Folders)
	if len(gone)+len(changed) == 0 && !otherFolders {
		s.tellUnread(now.Unread)
		return nil
	}
	slices.Sort(gone)
	slices.Sort(changed)
	if err := s.follow(ctx, event.Moved); err != nil {
		return err
	}
	first := index.Change{Gone: gone}
	if otherFolders {
		first.Folders = append([]string{}, now.Folders...)
	}
	if err := s.cfg.Index.Apply(ctx, first); err != nil {
		return err
	}
	for _, id := range gone {
		delete(s.known, id)
	}
	if otherFolders {
		s.folders = first.Folders
	}
	event.Notes = gone
	unread, err := s.take(ctx, changed, now.Files, &event)
	if err != nil {
		return err
	}
	s.tellUnread(errors.Join(now.Unread, unread))
	if len(event.Notes) > 0 || otherFolders {
		s.cfg.Signals.Notes(event)
	}
	return nil
}

// follow has what is kept of notes follow them to their new names.
func (s *Service) follow(ctx context.Context, moved []notesapi.Renamed) error {
	for _, m := range moved {
		if err := s.here.Load().versions.Move(ctx, m.From, m.To); err != nil {
			return err
		}
		if text, ok := s.written[m.From]; ok {
			delete(s.written, m.From)
			s.written[m.To] = text
		}
		s.moved[m.From] = m.To
	}
	return nil
}

// read reads notes for the index. The error is of those that cannot be read,
// which are left out and read again the next time.
func (s *Service) read(ctx context.Context, ids []notesapi.ID, files map[notesapi.ID]folder.File) ([]index.Note, error) {
	out := make([]index.Note, 0, len(ids))
	var unread error
	for _, id := range ids {
		text, err := s.here.Load().Read(id)
		if errors.Is(err, notesapi.ErrNoSuchNote) {
			continue
		}
		if err != nil {
			unread = errors.Join(unread, err)
			delete(s.known, id)
			continue
		}
		if ours, ok := s.written[id]; ok && !bytes.Equal(ours.Text, text) {
			s.keep(ctx, id, ours, 0)
			delete(s.written, id)
		}
		out = append(out, index.Note{ID: id, Stamp: files[id].Stamp, Modified: files[id].Modified, Digest: digest.Of(text)})
	}
	return out, unread
}

// tellUnread logs what cannot be read, once.
func (s *Service) tellUnread(err error) {
	said := ""
	if err != nil {
		said = err.Error()
	}
	if said != s.unread && err != nil {
		s.cfg.Log(fmt.Errorf("some notes are left out: %w", err))
	}
	s.unread = said
}

// wrote knows text again as what was written here.
func (s *Service) wrote(id notesapi.ID, text []byte) {
	s.written[id] = history.Text{Text: text, Written: s.cfg.Now()}
}

// was is what a note held before it was written.
func was(w folder.Written) history.Text { return history.Text{Text: w.Was, Written: w.Since} }

// keep keeps a version. The edit it is of is made whether or not that can be.
func (s *Service) keep(ctx context.Context, id notesapi.ID, was history.Text, apart time.Duration) {
	if err := s.here.Load().versions.Keep(ctx, id, was, s.cfg.Now(), apart); err != nil {
		s.cfg.Log(err)
	}
}

func limited(limit uint32) int { return int(min(limit, notesapi.MaxEntries)) }

// at are entries with the paths of their files.
func (s *Service) at(entries []notesapi.Entry, err error) ([]notesapi.Entry, error) {
	for i := range entries {
		entries[i].Path = s.here.Load().Path(entries[i].ID)
	}
	return entries, err
}

// Home is the folder of the notes.
func (s *Service) Home() string { return s.here.Load().Path("") }

// List is the notes of a view after a place in it.
func (s *Service) List(ctx context.Context, v notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error) {
	return s.at(s.cfg.Index.List(ctx, v, after, limited(limit)))
}

// Search finds notes by the beginnings of the words in them.
func (s *Service) Search(ctx context.Context, words string, limit uint32) ([]notesapi.Entry, error) {
	return s.at(s.cfg.Index.Search(ctx, words, limited(limit)))
}

// Find is Search that goes on as the index's does where that finds too little.
func (s *Service) Find(ctx context.Context, words string, limit uint32) (notesapi.Found, error) {
	found, err := s.cfg.Index.Find(ctx, words, limited(limit))
	found.Entries, err = s.at(found.Entries, err)
	return found, err
}

// Folders are the folders in the folder of the notes.
func (s *Service) Folders(ctx context.Context) ([]notesapi.Folder, error) {
	return s.cfg.Index.Folders(ctx)
}

// Tags are the tags of the notes.
func (s *Service) Tags(ctx context.Context) ([]notesapi.Tag, error) { return s.cfg.Index.Tags(ctx) }

// Entry is one note as a list shows it.
func (s *Service) Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error) {
	e, err := s.cfg.Index.Entry(ctx, id)
	if err != nil {
		return notesapi.Entry{}, err
	}
	e.Path = s.here.Load().Path(id)
	return e, nil
}

// Linked are the notes a link may mean.
func (s *Service) Linked(ctx context.Context, to notesapi.Link) ([]notesapi.Entry, error) {
	s.mu.Lock()
	to.ID = s.current(to.ID)
	s.mu.Unlock()
	return s.at(s.cfg.Index.Linked(ctx, to, notesapi.MaxEntries))
}

// LinksTo are the notes with a link to one.
func (s *Service) LinksTo(ctx context.Context, id notesapi.ID, limit uint32) ([]notesapi.Entry, error) {
	return s.at(s.cfg.Index.LinksTo(ctx, id, limited(limit)))
}

// Read is the text of a note.
func (s *Service) Read(_ context.Context, id notesapi.ID) ([]byte, error) {
	return s.here.Load().Read(id)
}

// Versions are what a note once held.
func (s *Service) Versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error) {
	return s.here.Load().versions.Versions(ctx, id)
}

// VersionText is the text of a version of a note.
func (s *Service) VersionText(ctx context.Context, id notesapi.ID, version int64) ([]byte, error) {
	return s.here.Load().versions.Text(ctx, id, version)
}

// Create makes a note.
func (s *Service) Create(ctx context.Context, in string, text []byte) (notesapi.Created, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := s.here.Load().Create(in, text, s.cfg.Now())
	if err != nil {
		return notesapi.Created{}, err
	}
	s.wrote(id, text)
	undo := s.undoing.Add(s.settled(func(ctx context.Context) (undolog.Step, error) { return s.trash(ctx, []notesapi.ID{id}) }))
	s.catchUp(ctx)
	return notesapi.Created{ID: id, Undo: undo}, nil
}

// Write makes an edit of a note. What it held before is a version unless that
// was written here in the same spell. One that was moved since it was read is
// written where it is now.
func (s *Service) Write(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ofBefore(id, from) {
		return s.writeBefore(ctx, id, from, to)
	}
	w, err := s.here.Load().Write(s.current(id), from, to)
	if err != nil {
		return notesapi.Written{}, err
	}
	out := notesapi.Written{ID: w.ID, Text: w.Text, Beside: w.Beside}
	if w.Was != nil && bytes.Equal(w.Was, w.Text) {
		return out, nil
	}
	if w.Was != nil {
		ours, known := s.written[w.ID]
		apart := spell
		if !known || !bytes.Equal(ours.Text, w.Was) {
			apart = 0
		}
		s.keep(ctx, w.ID, was(w), apart)
	}
	s.wrote(w.ID, w.Text)
	written := []notesapi.ID{w.ID}
	if w.Beside != "" {
		written = append(written, w.Beside)
	}
	s.catchUp(ctx, written...)
	return out, nil
}

// ofBefore reports an edit of a note as it is in the folder that was left, and is
// not in the one the notes are in.
func (s *Service) ofBefore(id notesapi.ID, from []byte) bool {
	if s.before == nil {
		return false
	}
	if is, err := s.here.Load().Read(id); err == nil && bytes.Equal(is, from) {
		return false
	}
	was, err := s.before.Read(id)
	return err == nil && bytes.Equal(was, from)
}

func (s *Service) writeBefore(ctx context.Context, id notesapi.ID, from, to []byte) (notesapi.Written, error) {
	w, err := s.before.Write(id, from, to)
	if err != nil {
		return notesapi.Written{}, err
	}
	if w.Was != nil && !bytes.Equal(w.Was, w.Text) {
		if err := s.before.versions.Keep(ctx, w.ID, was(w), s.cfg.Now(), spell); err != nil {
			s.cfg.Log(err)
		}
	}
	return notesapi.Written{ID: w.ID, Text: w.Text, Beside: w.Beside}, nil
}

// Attach keeps a picture beside a note.
func (s *Service) Attach(_ context.Context, id notesapi.ID, name string, data []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.here.Load().Attach(s.current(id), name, data)
}

// current is what a note is called now that went by id.
func (s *Service) current(id notesapi.ID) notesapi.ID {
	for {
		to, moved := s.moved[id]
		if !moved {
			return id
		}
		id = to
	}
}

// catchUp is refreshThese after a change made here, which stands whether or not
// the index can be told.
func (s *Service) catchUp(ctx context.Context, written ...notesapi.ID) {
	if err := s.refreshThese(ctx, written); err != nil {
		s.cfg.Log(err)
	}
}

func (s *Service) trash(ctx context.Context, ids []notesapi.ID) (undolog.Step, error) {
	if len(ids) == 0 {
		return nothing, nil
	}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	paths := make([]string, len(ids))
	for i, id := range ids {
		if _, err := s.here.Load().Read(id); errors.Is(err, notesapi.ErrNoSuchNote) || errors.Is(err, notesapi.ErrNotANote) {
			return nil, fmt.Errorf("delete the note: %w", err)
		}
		paths[i] = s.here.Load().Path(id)
	}
	back, err := s.cfg.Bin.Trash(ctx, paths)
	if err != nil {
		return nil, fmt.Errorf("delete %d notes: %w", len(ids), err)
	}
	return undoneBy(back, func(ctx context.Context) (undolog.Step, error) { return s.trash(ctx, ids) }), nil
}

// undoneBy is back, which again undoes: it finds the files where they are by
// then.
func undoneBy(back, again undolog.Step) undolog.Step {
	return func(ctx context.Context) (undolog.Step, error) {
		if _, err := back(ctx); err != nil {
			return nil, err
		}
		return again, nil
	}
}

// nothing is what undoes a change of no notes.
func nothing(context.Context) (undolog.Step, error) { return nothing, nil }

// Delete puts notes in the trash.
func (s *Service) Delete(ctx context.Context, ids []notesapi.ID) (notesapi.Token, error) {
	return s.change(ctx, func(ctx context.Context) (undolog.Step, error) { return s.trash(ctx, ids) })
}

// Move moves notes to a folder.
func (s *Service) Move(ctx context.Context, ids []notesapi.ID, to string) (notesapi.Moved, error) {
	var moved []notesapi.Renamed
	undo, err := s.change(ctx, func(ctx context.Context) (undolog.Step, error) {
		all := make([]notesapi.Renamed, len(ids))
		for i, id := range ids {
			all[i] = notesapi.Renamed{From: id, To: notesapi.ID(path.Join(to, path.Base(string(id))))}
		}
		var back undolog.Step
		var err error
		moved, back, err = s.moveAll(ctx, all)
		return back, err
	})
	return notesapi.Moved{Notes: moved, Undo: undo}, err
}

func (s *Service) moveAll(ctx context.Context, all []notesapi.Renamed) ([]notesapi.Renamed, undolog.Step, error) {
	var moved, back []notesapi.Renamed
	var taken folder.Taken
	var failed error
	for _, m := range all {
		id, took, err := s.here.Load().Move(m.From, m.To)
		if err != nil {
			failed = err
			break
		}
		taken = append(taken, took...)
		moved = append(moved, notesapi.Renamed{From: m.From, To: id})
		back = append(back, notesapi.Renamed{From: id, To: m.From})
	}
	undo := func(ctx context.Context) (undolog.Step, error) {
		_, again, err := s.moveAll(ctx, back)
		return again, err
	}
	if failed != nil {
		_, _, err := s.moveAll(ctx, back)
		return nil, nil, errors.Join(failed, err)
	}
	if err := s.here.Load().Leave(ctx, taken); err != nil {
		s.cfg.Log(fmt.Errorf("a picture stays where it was as well: %w", err))
	}
	return moved, undo, nil
}

// CreateFolder makes a folder.
func (s *Service) CreateFolder(ctx context.Context, name string) (notesapi.Token, error) {
	return s.change(ctx, func(context.Context) (undolog.Step, error) {
		if err := s.here.Load().CreateFolder(name); err != nil {
			return nil, err
		}
		return func(ctx context.Context) (undolog.Step, error) { return s.trashFolder(ctx, name) }, nil
	})
}

// RenameFolder gives a folder another path.
func (s *Service) RenameFolder(ctx context.Context, from, to string) (notesapi.Token, error) {
	return s.change(ctx, s.renaming(from, to))
}

func (s *Service) renaming(from, to string) undolog.Step {
	return func(context.Context) (undolog.Step, error) {
		if err := s.here.Load().RenameFolder(from, to); err != nil {
			return nil, err
		}
		return s.renaming(to, from), nil
	}
}

// DeleteFolder puts a folder in the trash with all that is in it.
func (s *Service) DeleteFolder(ctx context.Context, name string) (notesapi.Token, error) {
	return s.change(ctx, func(ctx context.Context) (undolog.Step, error) { return s.trashFolder(ctx, name) })
}

func (s *Service) trashFolder(ctx context.Context, name string) (undolog.Step, error) {
	at, err := s.here.Load().FolderPath(name)
	if err != nil {
		return nil, fmt.Errorf("delete the folder: %w", err)
	}
	back, err := s.cfg.Bin.Trash(ctx, []string{at})
	if err != nil {
		return nil, fmt.Errorf("delete the folder %s: %w", name, err)
	}
	return undoneBy(back, func(ctx context.Context) (undolog.Step, error) { return s.trashFolder(ctx, name) }), nil
}

// Pin pins notes, or lets go of them.
func (s *Service) Pin(ctx context.Context, ids []notesapi.ID, pinned bool) (notesapi.Token, error) {
	return s.change(ctx, func(ctx context.Context) (undolog.Step, error) { return s.pin(ctx, ids, pinned) })
}

func (s *Service) pin(ctx context.Context, ids []notesapi.ID, pinned bool) (undolog.Step, error) {
	var changed []notesapi.ID
	back := func(ctx context.Context) (undolog.Step, error) { return s.pin(ctx, changed, !pinned) }
	for _, id := range ids {
		is, err := s.here.Load().Read(id)
		if err == nil && digest.Of(is).Pinned != pinned {
			if err = s.say(id, is, digest.Pin(is, pinned)); err == nil {
				changed = append(changed, id)
			}
		}
		if err != nil {
			_, undone := back(ctx)
			return nil, errors.Join(fmt.Errorf("pin the note: %w", err), undone)
		}
	}
	return back, nil
}

// say makes an edit of what a note says of itself, before which none is kept.
func (s *Service) say(id notesapi.ID, from, to []byte) error {
	w, err := s.here.Load().Write(id, from, to)
	if err != nil {
		return err
	}
	if _, ours := s.written[id]; ours {
		s.wrote(id, w.Text)
	}
	return nil
}

// SetIcon gives a note an icon, "" for none.
func (s *Service) SetIcon(ctx context.Context, id notesapi.ID, icon string) (notesapi.Token, error) {
	return s.change(ctx, func(context.Context) (undolog.Step, error) { return s.setIcon(id, icon) })
}

func (s *Service) setIcon(id notesapi.ID, icon string) (undolog.Step, error) {
	id = s.current(id)
	is, err := s.here.Load().Read(id)
	if err == nil {
		err = s.say(id, is, digest.SetIcon(is, icon))
	}
	if err != nil {
		return nil, fmt.Errorf("give the note an icon: %w", err)
	}
	was := digest.Of(is).Icon
	return func(context.Context) (undolog.Step, error) { return s.setIcon(id, was) }, nil
}

// Restore has a note hold again what it did in a version.
func (s *Service) Restore(ctx context.Context, id notesapi.ID, version int64) (notesapi.Token, error) {
	return s.change(ctx, func(ctx context.Context) (undolog.Step, error) {
		id := s.current(id)
		text, err := s.here.Load().versions.Text(ctx, id, version)
		if err != nil {
			return nil, err
		}
		is, err := s.here.Load().Read(id)
		if err != nil {
			return nil, fmt.Errorf("restore the note: %w", err)
		}
		return s.edit(ctx, id, is, text)
	})
}

// edit makes the edit from one text to another, before which a note is always
// kept.
func (s *Service) edit(ctx context.Context, id notesapi.ID, from, to []byte) (undolog.Step, error) {
	w, err := s.here.Load().Write(id, from, to)
	if err != nil {
		return nil, fmt.Errorf("restore the note: %w", err)
	}
	if w.Was != nil {
		s.keep(ctx, w.ID, was(w), 0)
	}
	s.wrote(w.ID, w.Text)
	return func(ctx context.Context) (undolog.Step, error) { return s.edit(ctx, s.current(w.ID), to, from) }, nil
}

// change makes a change that can be undone.
func (s *Service) change(ctx context.Context, do undolog.Step) (notesapi.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	back, err := s.settled(do)(ctx)
	if err != nil {
		return "", err
	}
	return s.undoing.Add(back), nil
}

// settled is do with the index brought up to date after it, and after what
// undoes it.
func (s *Service) settled(do undolog.Step) undolog.Step {
	return func(ctx context.Context) (undolog.Step, error) {
		back, err := do(ctx)
		s.catchUp(ctx)
		if err != nil {
			return nil, err
		}
		return s.settled(back), nil
	}
}

// Undo undoes a change.
func (s *Service) Undo(ctx context.Context, token notesapi.Token) (notesapi.Token, error) {
	return s.change(ctx, func(ctx context.Context) (undolog.Step, error) {
		undo, ok := s.undoing.Take(token)
		if !ok {
			return nil, notesapi.ErrNoUndo
		}
		return undo(ctx)
	})
}
