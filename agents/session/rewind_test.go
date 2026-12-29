package session

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/modeltest"
	"github.com/stubbedev/lys/agents/tool"
)

// files are those of the project, with what they hold and their modes.
func (h *harness) files() map[string]string {
	h.t.Helper()
	out := map[string]string{}
	root := filepath.Join(h.dir, "work")
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		out[strings.TrimPrefix(path, root+"/")] = info.Mode().String() + " " + string(data)
		return err
	}); err != nil {
		h.t.Fatal(err)
	}
	return out
}

func (h *harness) chmod(path string, mode os.FileMode) {
	h.t.Helper()
	if err := os.Chmod(filepath.Join(h.dir, path), mode); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) rewind(prompt agentsapi.MessageID, restore agentsapi.Restores) agentsapi.Rewound {
	h.t.Helper()
	done, err := h.Rewind(h.t.Context(), agentsapi.Rewind{Session: h.id, Prompt: prompt, Restore: restore})
	if err != nil {
		h.t.Fatal(err)
	}
	if done.Undo == 0 || h.view().Session.Undo != done.Undo {
		h.t.Errorf("the rewind %d undoes it, and the session says %d", done.Undo, h.view().Session.Undo)
	}
	return done
}

func (h *harness) undo(id agentsapi.RewindID) (agentsapi.Rewound, error) {
	return h.UndoRewind(h.t.Context(), agentsapi.UndoRewind{Session: h.id, Rewind: id})
}

// restart ends the service and begins another over what it stored.
func (h *harness) restart(m *modeltest.Model) {
	h.t.Helper()
	if err := h.Close(); err != nil {
		h.t.Fatal(err)
	}
	h.Service = h.open(h.t, h.dir, models{large: m, small: m})
}

func sayOK(int, model.Request) modeltest.Answer { return modeltest.Say("ok") }

func TestARewindIsUndoneWithAllThatWasDoneByHand(t *testing.T) {
	for _, tc := range []struct {
		restore  agentsapi.Restores
		restart  bool
		returned int
	}{
		{agentsapi.RestoreBoth, false, 6}, {agentsapi.RestoreBoth, true, 6}, {agentsapi.RestoreFiles, true, 0}, {agentsapi.RestoreConversation, true, 6},
	} {
		t.Run(string(tc.restore), func(t *testing.T) {
			m := modeltest.New(modeltest.Say("said"), modeltest.Use(use("c", "write", "2")), modeltest.Say("done"), modeltest.Say("last"))
			with(t, m, nil, func(t *testing.T, h *harness) {
				h.tools = []tool.Tool{h.writes()}
				h.put(map[string]string{"a": "1", "script": "one", "gone": "x"})
				h.ask("one")
				h.ask("two")
				h.put(map[string]string{"mine": "typed\x00by hand", "script": "two"})
				h.chmod("work/mine", 0o640)
				h.chmod("work/script", 0o755)
				if err := os.Remove(filepath.Join(h.dir, "work", "gone")); err != nil {
					t.Fatal(err)
				}
				h.ask("three")
				if err := h.host.SetTodos(t.Context(), []agentsapi.Todo{{Text: "to do", Status: agentsapi.TodoPending}}); err != nil {
					t.Fatal(err)
				}
				two := h.prompts()[1]
				if _, err := h.LookBack(t.Context(), agentsapi.LookBack{Session: h.id, Prompt: two}); err != nil {
					t.Fatal(err)
				}
				h.put(map[string]string{"mine": "typed since the look", "a": "by hand"})
				files, before := h.files(), h.view()

				done := h.rewind(two, tc.restore)
				if len(done.Left) > 0 || maps.Equal(h.files(), files) != (tc.restore == agentsapi.RestoreConversation) {
					t.Errorf("it did %+v, and there is %v", done, h.files())
				}
				rewound := h.files()
				if tc.restart {
					h.restart(m)
				}
				undone, err := h.undo(done.Undo)
				if err != nil || undone.Changed != done.Changed || undone.Returned != tc.returned || (undone.Undo != 0) != tc.restore.Files() {
					t.Errorf("undoing it did %+v, %v", undone, err)
				}
				if got := h.files(); !maps.Equal(got, files) {
					t.Errorf("there is %q, want %q", got, files)
				}
				after := h.view()
				if shown(after.Messages) != shown(before.Messages) || !reflect.DeepEqual(after.Session.Todos, before.Session.Todos) || after.Session.Context != before.Session.Context {
					t.Errorf("the session is %+v, want %+v", after, before)
				}
				if !tc.restore.Files() {
					return
				}
				if _, err := h.undo(undone.Undo); err != nil || !maps.Equal(h.files(), rewound) {
					t.Errorf("undoing that leaves %v, want %v; %v", h.files(), rewound, err)
				}
			})
		})
	}
}

func TestAFollowerSeesAnUndoneRewind(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.ask("one")
		h.ask("two")
		followed := h.view()
		done := h.rewind(h.prompts()[0], agentsapi.RestoreConversation)
		h.shows("")
		if _, err := h.undo(done.Undo); err != nil {
			t.Fatal(err)
		}
		want, enough := h.view(), errors.New("enough")
		if err := h.Follow(t.Context(), agentsapi.Follow{Topic: agentsapi.TopicOf(h.id), After: followed.Cursor}, func(e agentsapi.Event) error {
			if err := followed.Apply(e); err != nil {
				return err
			}
			if followed.Cursor == want.Cursor {
				return enough
			}
			return nil
		}); !errors.Is(err, enough) || !reflect.DeepEqual(followed.Messages, want.Messages) || !reflect.DeepEqual(followed.Session, want.Session) {
			t.Errorf("it holds %+v, want %+v; %v", followed, want, err)
		}
	})
}

func TestRewindsAreUndoneWithThoseAfterThem(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		for _, text := range []string{"one", "two", "three"} {
			h.ask(text)
		}
		whole, prompts := shown(h.view().Messages), h.prompts()
		first := h.rewind(prompts[2], agentsapi.RestoreConversation)
		second := h.rewind(prompts[1], agentsapi.RestoreConversation)
		h.shows("prompt:one | answer:ok")
		if _, err := h.undo(second.Undo); err != nil || h.view().Session.Undo != first.Undo {
			t.Errorf("then %d undoes the latest, want %d; %v", h.view().Session.Undo, first.Undo, err)
		}
		h.shows("prompt:one | answer:ok | prompt:two | answer:ok")
		h.rewind(prompts[0], agentsapi.RestoreConversation)
		if done, err := h.undo(first.Undo); err != nil || done.Returned != 6 {
			t.Errorf("it did %+v, %v", done, err)
		}
		h.shows(whole)
		if _, err := h.undo(first.Undo); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("undone twice: %v", err)
		}
		if _, err := h.undo(99); !errors.Is(err, agentsapi.ErrNotFound) {
			t.Errorf("one there was not: %v", err)
		}
	})
}

func TestTheNextPromptEndsWhatOfTheConversationCanComeBack(t *testing.T) {
	for _, restore := range []agentsapi.Restores{agentsapi.RestoreBoth, agentsapi.RestoreConversation} {
		t.Run(string(restore), func(t *testing.T) {
			with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
				h.put(map[string]string{"a": "1"})
				h.ask("one")
				h.put(map[string]string{"a": "by hand"})
				done := h.rewind(h.prompts()[0], restore)
				h.ask("anew")
				undone, err := h.undo(done.Undo)
				h.holds("a", "by hand")
				h.shows("prompt:anew | answer:ok")
				if restore.Files() {
					if err != nil || undone.Returned != 0 || undone.Changed != 1 {
						t.Errorf("it did %+v, %v", undone, err)
					}
					return
				}
				if !errors.Is(err, agentsapi.ErrNotFound) || h.view().Session.Undo != 0 {
					t.Errorf("the session says %d undoes it, and that says %v", h.view().Session.Undo, err)
				}
			})
		})
	}
}

func TestNothingIsPutBackUnlessWhatIsThereIsKeptFirst(t *testing.T) {
	for name, spoil := range map[string]func(h *harness){
		"no room": func(h *harness) {
			root := filepath.Join(h.dir, "kept")
			if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err == nil && d.IsDir() {
					h.t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
					defer func() { _ = os.Chmod(path, 0o500) }()
				}
				return err
			}); err != nil {
				h.t.Fatal(err)
			}
			if os.WriteFile(filepath.Join(root, "probe"), nil, 0o600) == nil {
				h.t.Skip("this user writes where nobody may")
			}
		},
		"personal": func(h *harness) {
			if err := os.Symlink("work", filepath.Join(h.dir, "home")); err != nil {
				h.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
				h.put(map[string]string{"a": "1"})
				h.ask("one")
				h.turns.Wait()
				h.put(map[string]string{"a": "by hand", "mine": "typed"})
				files := h.files()
				spoil(h)
				_, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: h.prompts()[0], Restore: agentsapi.RestoreBoth})
				if err == nil || !strings.Contains(err.Error(), "no file was put back") {
					t.Errorf("it says %v", err)
				}
				if got := h.files(); !maps.Equal(got, files) {
					t.Errorf("there is %v, want %v", got, files)
				}
				h.shows("prompt:one | answer:ok")
			})
		})
	}
}

func TestARewindThatFailsHalfWayIsUndone(t *testing.T) {
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		sub := filepath.Join(h.dir, "work", "sub")
		if err := os.Mkdir(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		h.put(map[string]string{"a": "1", "sub/b": "1"})
		h.ask("one")
		h.put(map[string]string{"a": "by hand", "sub/b": "by hand"})
		files := h.files()
		t.Cleanup(func() { _ = os.Chmod(sub, 0o700) })
		h.chmod("work/sub", 0o500)
		if os.WriteFile(filepath.Join(sub, "probe"), nil, 0o600) == nil {
			t.Skip("this user writes where nobody may")
		}
		_, err := h.Rewind(t.Context(), agentsapi.Rewind{Session: h.id, Prompt: h.prompts()[0], Restore: agentsapi.RestoreBoth})
		if err == nil || !strings.Contains(err.Error(), "1 of 2 were changed") {
			t.Errorf("it says %v", err)
		}
		h.holds("a", "1")
		h.shows("prompt:one | answer:ok")
		h.chmod("work/sub", 0o700)
		if done, err := h.undo(h.view().Session.Undo); err != nil || done.Changed != 1 || !maps.Equal(h.files(), files) {
			t.Errorf("undoing it did %+v and left %v, want %v; %v", done, h.files(), files, err)
		}
	})
}

func TestAChangeIsOfTheSessionOrOfSomebodyElse(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(h *harness)
		want   agentsapi.Writer
	}{
		"its tool":         {func(*harness) {}, agentsapi.WriterSession},
		"by hand after it": {func(h *harness) { h.put(map[string]string{"a": "3"}) }, agentsapi.WriterOther},
		"deleted by hand": {func(h *harness) {
			if err := os.Remove(filepath.Join(h.dir, "work", "a")); err != nil {
				h.t.Fatal(err)
			}
		}, agentsapi.WriterOther},
		"only the mode": {func(h *harness) { h.put(map[string]string{"a": "1"}); h.chmod("work/a", 0o755) }, agentsapi.WriterOther},
	} {
		t.Run(name, func(t *testing.T) {
			m := modeltest.New(modeltest.Use(use("c", "write", "1")), modeltest.Use(use("d", "write", "2")), modeltest.Say("done"))
			with(t, m, nil, func(t *testing.T, h *harness) {
				h.tools = []tool.Tool{h.writes()}
				h.put(map[string]string{"a": "1"})
				h.ask("one")
				tc.change(h)
				past, err := h.LookBack(t.Context(), agentsapi.LookBack{Session: h.id, Prompt: h.prompts()[0]})
				others := 0
				if tc.want == agentsapi.WriterOther {
					others = 1
				}
				if err != nil || len(past.Changes) != 1 || past.Changes[0].By != tc.want || past.Others != others {
					t.Errorf("it tells %+v, %v", past, err)
				}
			})
		})
	}
}

// another begins a session in another project.
func (h *harness) another(name string) {
	h.t.Helper()
	root := filepath.Join(h.dir, name)
	if err := os.MkdirAll(root, 0o700); err != nil {
		h.t.Fatal(err)
	}
	w, err := h.OpenWorkspace(h.t.Context(), agentsapi.OpenWorkspace{Root: root})
	if err != nil {
		h.t.Fatal(err)
	}
	h.session.Workspace = w.ID
	s, err := h.CreateSession(h.t.Context(), h.session)
	if err != nil {
		h.t.Fatal(err)
	}
	h.id = s.ID
}

// keeps says of each prompt of the session whether its files are kept.
func (h *harness) keeps() (out []bool) {
	h.t.Helper()
	for _, p := range h.prompts() {
		past, err := h.LookBack(h.t.Context(), agentsapi.LookBack{Session: h.id, Prompt: p})
		if err != nil {
			h.t.Fatal(err)
		}
		out = append(out, past.Kept)
	}
	return out
}

func TestTheOldestFilesOfAllProjectsMakeRoom(t *testing.T) {
	const size = 1 << 16
	big := func(c string) string { return strings.Repeat(c, size) }
	for name, tc := range map[string]struct {
		most  int64
		first []bool
		other []bool
	}{
		"room for all":    {8 * size, []bool{true, true, true}, []bool{true}},
		"for one less":    {5*size - 1, []bool{false, true, true}, []bool{true}},
		"for three":       {4*size - 1, []bool{false, false, true}, []bool{true}},
		"for almost none": {1, []bool{false, false, false}, []bool{false}},
	} {
		t.Run(name, func(t *testing.T) {
			with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
				h.start()
				one := h.id
				for _, c := range []string{"a", "b", "c"} {
					h.put(map[string]string{"f": big(c)})
					h.ask(c)
				}
				h.put(map[string]string{"f": big("d")})
				done := h.rewind(h.prompts()[2], agentsapi.RestoreFiles)
				h.another("other")
				if err := os.WriteFile(filepath.Join(h.dir, "other", "f"), []byte(big("e")), 0o600); err != nil {
					t.Fatal(err)
				}
				h.ask("e")
				h.turns.Wait()
				h.mu.Lock()
				h.deps.MostKept = tc.most
				if total := h.kept.total(); total < 5*size {
					t.Errorf("only %d bytes are counted", total)
				}
				h.mu.Unlock()
				if err := h.tidy(t.Context()); err != nil {
					t.Fatal(err)
				}
				if got := h.keeps(); !slices.Equal(got, tc.other) {
					t.Errorf("of the other project there is kept %v, want %v", got, tc.other)
				}
				h.id = one
				if got := h.keeps(); !slices.Equal(got, tc.first) {
					t.Errorf("there is kept %v, want %v", got, tc.first)
				}
				if _, err := h.undo(done.Undo); err != nil {
					t.Errorf("the latest rewind cannot be undone: %v", err)
				}
				h.holds("f", big("d"))
			})
		})
	}
}

func TestAProjectThatIsGoneLosesItsFilesInTime(t *testing.T) {
	const day = 24 * time.Hour
	with(t, modeltest.Func(sayOK), nil, func(t *testing.T, h *harness) {
		h.put(map[string]string{"a": "1"})
		h.ask("one")
		h.rewind(h.prompts()[0], agentsapi.RestoreFiles)
		h.turns.Wait()
		work, away := filepath.Join(h.dir, "work"), filepath.Join(h.dir, "away")
		move := func(from, to string) {
			if err := os.Rename(from, to); err != nil {
				t.Fatal(err)
			}
		}
		tidied := func(want int) {
			t.Helper()
			if err := h.tidy(t.Context()); err != nil {
				t.Fatal(err)
			}
			if held, err := h.deps.Store.CheckpointsEverywhere(t.Context()); err != nil || len(held) != want {
				t.Errorf("there stay %d, want %d; %v", len(held), want, err)
			}
		}
		time.Sleep(40 * day)
		tidied(2)
		move(work, away)
		tidied(2)
		time.Sleep(29 * day)
		tidied(2)
		move(away, work)
		tidied(2)
		move(work, away)
		tidied(2)
		time.Sleep(29 * day)
		tidied(2)
		time.Sleep(day)
		tidied(0)
		if left, err := filepath.Glob(filepath.Join(h.dir, "kept", "*", "*", "*")); err != nil || len(left) > 0 {
			t.Errorf("there stay the files %v, %v", left, err)
		}
	})
}
