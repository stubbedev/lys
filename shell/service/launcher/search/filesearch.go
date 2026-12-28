package search

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
)

// recentRank lifts a recent file over one merely indexed.
const recentRank = 24

// fileSearch is what a session's searches of the file index work in,
// reused from one to the next.
type fileSearch struct {
	// recent are the snapshot's recent files, and noted the folders
	// holding one of them or a file learned: the only ones whose files'
	// paths are worth putting together before they are known to show.
	recent map[string]struct{}
	noted  map[string]struct{}
	file   foundFile
	path   []byte
	top    []foundFile
	query  fileQuery
}

// foundFile is a file on its way into the rows found: recent is one of
// the recent files, boost what its history adds, order its place in the
// recent files and then the index.
type foundFile struct {
	fileindex.File
	recent bool
	boost  int32
	score  int32
	order  int
}

// fileJudge says which files a search finds and in what order.
type fileJudge interface {
	// enter comes to the files of folder, false to pass over them.
	enter(folder string) bool
	// score is f's, false to leave it out.
	score(f *foundFile) (int32, bool)
	// compare orders the files found, the best first.
	compare(a, b *foundFile) int
}

// Search implements Searcher: the files whose name, or name and folder,
// hold every word of the query, and for an empty one every file, those
// used most first.
func (f *Files) Search(ask Ask) []Found { return f.find(ask, f.judge(ask)) }

// judge finds what ask asks for.
func (f *Files) judge(ask Ask) fileJudge {
	if ask.Query.Empty() {
		return everyFile{}
	}
	f.search.query.words, f.search.query.home = ask.Query, f.cfg.Home
	return &f.search.query
}

// Used implements Recaller.
func (f *Files) Used(ask Ask) []Found { return f.find(ask, usedFiles{&f.search}) }

// Find implements Finder: a file's row is known by its path.
func (f *Files) Find(id string) (Found, bool) {
	snap := f.cfg.Index.Snapshot()
	if !strings.HasPrefix(id, "/") {
		return Found{}, false
	}
	folder, name := splitPath(id)
	if slices.Contains(snap.Recent, id) {
		return f.found(fileindex.File{Folder: folder, Name: name}, 0), true
	}
	for _, dir := range snap.Folders {
		if dir.Path != folder {
			continue
		}
		for _, child := range dir.All() {
			if child.Name == name {
				return f.found(fileindex.File{Folder: folder, Child: child}, 0), true
			}
		}
	}
	return Found{}, false
}

// splitPath is the folder path is in and its name there.
func splitPath(path string) (folder, name string) {
	i := strings.LastIndexByte(path, '/')
	return path[:max(i, 1)], path[i+1:]
}

// find is the rows of the files judge finds among the recent files and
// the index's, each once.
func (f *Files) find(ask Ask, judge fileJudge) []Found {
	s := &f.search
	snap := f.cfg.Index.Snapshot()
	s.note(snap.Recent, ask.Learned)
	clear(s.top)
	s.top = s.top[:0]
	c := &s.file
	c.order, c.recent = 0, true
	for _, p := range snap.Recent {
		c.Folder, c.Name = splitPath(p)
		c.Dir = false
		if judge.enter(c.Folder) {
			s.path = append(s.path[:0], p...)
			c.boost = ask.Learned.boost(s.path)
			s.offer(judge, ask.Limit)
		}
		c.order++
	}
	c.recent = false
	for _, dir := range snap.Folders {
		if !judge.enter(dir.Path) {
			continue
		}
		c.Folder = dir.Path
		_, noted := s.noted[dir.Path]
		for _, c.Child = range dir.All() {
			c.order++
			c.boost = 0
			if noted {
				s.path = c.AppendPath(s.path[:0])
				if _, dup := s.recent[string(s.path)]; dup {
					continue
				}
				c.boost = ask.Learned.boost(s.path)
			}
			s.offer(judge, ask.Limit)
		}
	}
	*c = foundFile{}
	out := make([]Found, len(s.top))
	for i := range s.top {
		out[i] = f.found(s.top[i].File, s.top[i].score)
	}
	return out
}

// note reads the recent files and the folders of those learned.
func (s *fileSearch) note(recent []string, learned Learned) {
	if s.recent == nil {
		s.recent, s.noted = map[string]struct{}{}, map[string]struct{}{}
	}
	clear(s.recent)
	clear(s.noted)
	note := func(path string) {
		if strings.HasPrefix(path, "/") {
			folder, _ := splitPath(path)
			s.noted[folder] = struct{}{}
		}
	}
	for _, p := range recent {
		s.recent[p] = struct{}{}
		note(p)
	}
	for key := range learned.overall {
		note(key)
	}
}

// offer keeps the file at hand among the limit best judge finds.
func (s *fileSearch) offer(judge fileJudge, limit int) {
	c := &s.file
	score, ok := judge.score(c)
	if !ok {
		return
	}
	c.score = score
	if len(s.top) == limit && judge.compare(c, &s.top[limit-1]) >= 0 {
		return
	}
	if len(s.top) == limit {
		s.top = s.top[:limit-1]
	}
	at := len(s.top)
	for at > 0 && judge.compare(c, &s.top[at-1]) < 0 {
		at--
	}
	s.top = slices.Insert(s.top, at, *c)
}

// found is file's row, scored score.
func (f *Files) found(file fileindex.File, score int32) Found {
	path := file.Path()
	row := fileRow{title: path[len(path)-len(file.Name):], shown: xdg.CollapseHome(file.Folder, f.cfg.Home)}
	return Found{Entry: f.entry(&fileData{path: path, dir: file.Dir}, row, nil), Score: score}
}

// fileQuery finds the files a query matches, as a row of theirs would be
// matched: by the title, else the title and the folder shown.
type fileQuery struct {
	words *launchermatch.FuzzyQuery
	home  string
	// tail is the folder at hand as it follows a title, and needs what a
	// title must hold ahead of it.
	tail  []rune
	needs []int
	hay   []rune
}

func (q *fileQuery) enter(folder string) bool {
	q.tail = append(q.tail[:0], ' ')
	if rest, ok := xdg.CutHome(folder, q.home); ok {
		q.tail, folder = append(q.tail, '~'), rest
	}
	q.tail = launchermatch.AppendHaystack(q.tail, folder)
	q.needs = q.words.AppendNeeds(q.needs[:0], q.tail)
	return true
}

func (q *fileQuery) score(f *foundFile) (int32, bool) {
	if q.words.Misses(q.needs, f.Name) {
		return 0, false
	}
	q.hay = launchermatch.AppendHaystack(q.hay[:0], f.Name)
	title := len(q.hay)
	q.hay = append(q.hay, q.tail...)
	score, ok := scoreRow(q.words, q.hay, title)
	if f.recent {
		score += recentRank
	}
	return score + f.boost, ok
}

// compare orders as better does the rows of the files.
func (*fileQuery) compare(a, b *foundFile) int { return betterFile(a, b) }

func betterFile(a, b *foundFile) int {
	if c := cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(len(a.Name), len(b.Name)), strings.Compare(a.Name, b.Name)); c != 0 {
		return c
	}
	n := min(len(a.Folder), len(b.Folder))
	if c := strings.Compare(a.Folder[:n], b.Folder[:n]); c != 0 {
		return c
	}
	return strings.Compare(a.Path(), b.Path())
}

// everyFile finds every file, those used most first, else in their order.
type everyFile struct{}

func (everyFile) enter(string) bool                { return true }
func (everyFile) score(f *foundFile) (int32, bool) { return f.boost, true }
func (everyFile) compare(a, b *foundFile) int {
	return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.order, b.order))
}

// usedFiles finds the files that get used, all of them in noted folders.
type usedFiles struct{ search *fileSearch }

func (u usedFiles) enter(folder string) bool {
	_, ok := u.search.noted[folder]
	return ok
}
func (usedFiles) score(f *foundFile) (int32, bool) { return f.boost, f.boost > 0 }
func (usedFiles) compare(a, b *foundFile) int      { return betterFile(a, b) }
