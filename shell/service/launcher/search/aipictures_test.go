package search

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/model/access"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// pngHead begins every PNG.
const pngHead = "\x89PNG\x0d\x0a\x1a\x0a"

// fakePictures reads any picture as a PNG naming where it was from.
type fakePictures struct{}

func (fakePictures) Named(name string) bool { return strings.HasSuffix(name, ".png") }

func (fakePictures) Read(_ context.Context, from PictureSource) ([]byte, error) {
	switch from := from.(type) {
	case PictureFile:
		return []byte(pngHead + string(from)), nil
	case PictureData:
		if len(from) == 0 {
			return nil, errors.New("no picture")
		}
		return append([]byte(pngHead), from...), nil
	}
	return nil, errors.ErrUnsupported
}

func pictureChat(t *testing.T, cfg config.LauncherAIConfig, provider aiProvider, d AIDeps) (*AI, *aiChatSession, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chats.json")
	d.Chats, d.Pictures = NewAIChatStore(path, aiNow), fakePictures{}
	ai := testAI(t, cfg, provider, d)
	return ai, chatOf(ai.NewChat().(Push).Level), path
}

func attach(t *testing.T, s *aiChatSession, pictures ...string) {
	t.Helper()
	for _, p := range pictures {
		if out := s.Attach(t.Context(), []PictureSource{PictureData(p)}); out != (Stay{}) {
			t.Fatalf("attaching %s answers %+v", p, out)
		}
	}
}

func attachedNow(s *aiChatSession) []string {
	var out []string
	for _, a := range s.Conversation().Attached {
		out = append(out, strings.TrimPrefix(string(a.Data), pngHead))
	}
	return out
}

func storedPictures(t *testing.T, path string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(strings.TrimSuffix(path, ".json"), "*.pictures", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestPicturesAreSentKeptAndDroppedWithTheirMessage(t *testing.T) {
	provider := echoing()
	ai, s, path := pictureChat(t, config.LauncherAIConfig{}, provider, AIDeps{})
	attach(t, s, "one", "two", "three")
	s.Detach(s.Conversation().Attached[1].ID)
	if got := attachedNow(s); !slices.Equal(got, []string{"one", "three"}) {
		t.Fatalf("attached %q", got)
	}
	if _, ok := s.ask(t.Context(), "").(Replace); !ok {
		t.Fatal("a message of pictures alone is not sent")
	}
	s.run(t.Context())
	sent := provider.calls[0].messages[0]
	if len(sent.Pictures) != 2 || len(attachedNow(s)) != 0 {
		t.Fatalf("sent %+v with %q still attached", sent, attachedNow(s))
	}
	if got := s.Conversation().Title; got != shelllocale.T("launcher-ai-picture") {
		t.Errorf("the chat is titled %q", got)
	}

	chats, err := NewAIChatStore(path, aiNow).List()
	if err != nil || len(chats) != 1 || !slices.Equal(chats[0].Messages[0].Pictures, sent.Pictures) {
		t.Fatalf("reopened as %+v, %v; want the pictures %q", chats, err, sent.Pictures)
	}
	if data, err := os.ReadFile(sent.Pictures[0]); err != nil || string(data) != pngHead+"one" {
		t.Errorf("the picture kept holds %q, %v", data, err)
	}

	edit := s.Offer(message(1)).Actions[0]
	edit.Run(t.Context())
	if got := attachedNow(s); !slices.Equal(got, []string{"one", "three"}) {
		t.Fatalf("editing the message attaches %q", got)
	}
	s.Detach(s.Conversation().Attached[0].ID)
	s.ask(t.Context(), "and now?")
	s.run(t.Context())
	if got := storedPictures(t, path); !slices.Equal(got, sent.Pictures[1:]) {
		t.Errorf("after the edit %q are kept, want %q", got, sent.Pictures[1:])
	}
	if err := ai.chats.Delete(s.snapshot().ID); err != nil {
		t.Fatal(err)
	}
	if got := storedPictures(t, path); len(got) != 0 {
		t.Errorf("a deleted chat leaves %q", got)
	}
}

func TestEndingAnEditLetsGoOfItsPictures(t *testing.T) {
	_, s, _ := pictureChat(t, config.LauncherAIConfig{}, echoing(), AIDeps{})
	attach(t, s, "one")
	s.EndEdit()
	if got := attachedNow(s); len(got) != 0 {
		t.Errorf("%q stay attached", got)
	}
}

func modelWith(capabilities ...string) config.LauncherAIConfig {
	return config.LauncherAIConfig{Providers: []config.LauncherAIProvider{{
		Name: "fake", Type: config.ProviderOllama, DefaultModel: "m", Models: []config.LauncherAIModel{{ID: "m", Capabilities: capabilities}},
	}}}
}

func TestWhatTakesNoPicturesSaysSoBeforeAnythingIsSent(t *testing.T) {
	for _, c := range []struct {
		name  string
		cfg   config.LauncherAIConfig
		d     AIDeps
		takes bool
	}{
		{"an unknown model", modelWith(), AIDeps{}, true},
		{"a model with vision", modelWith("tools", config.CapabilityVision), AIDeps{}, true},
		{"a model without vision", modelWith("tools"), AIDeps{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			provider := echoing()
			_, s, _ := pictureChat(t, c.cfg, provider, c.d)
			said, _ := s.Attach(t.Context(), []PictureSource{PictureData("one")}).(Stay)
			if got := len(attachedNow(s)) == 1; got != c.takes || (said.Message == "") != c.takes {
				t.Errorf("takes the picture: %v saying %q, want %v", got, said.Message, c.takes)
			}
			if _, leads := s.ChoosePicture().(Push); leads != c.takes {
				t.Errorf("leads to the picture files: %v, want %v", leads, c.takes)
			}
			offers := slices.Contains(offered(s.Offer(conversation.Target{})), shelllocale.T("launcher-ai-attach"))
			if offers != c.takes {
				t.Errorf("offers to attach: %v, want %v", offers, c.takes)
			}
			if provider.callCount() != 0 {
				t.Error("something was sent")
			}
		})
	}
	if (&externalChatBackend{}).Capabilities().Pictures {
		t.Error("a program of its own takes pictures")
	}
}

func TestAPictureThatCannotBeReadIsNotAttached(t *testing.T) {
	_, s, _ := pictureChat(t, config.LauncherAIConfig{}, echoing(), AIDeps{})
	if _, ok := s.Attach(t.Context(), []PictureSource{PictureData("")}).(Failed); !ok || len(attachedNow(s)) != 0 {
		t.Error("a picture that cannot be read is attached")
	}
}

func TestAModelWithoutVisionIsToldOfEarlierPictures(t *testing.T) {
	provider := echoing()
	_, s, _ := pictureChat(t, modelWith("tools"), provider, AIDeps{})
	s.chat.Messages = []AIChatMessage{{Role: "user", Content: "look", Pictures: []string{"/a.png"}}, {Role: "assistant", Content: "nice"}}
	s.ask(t.Context(), "why?")
	s.run(t.Context())
	if got := provider.calls[0].messages[0]; got.Content != "[picture not shown]\nlook" || len(got.Pictures) != 0 {
		t.Errorf("the earlier message is sent as %+v", got)
	}
	logtest.Capture(t)
	s.chat.Messages = s.chat.Messages[:1]
	s.run(t.Context())
	last := s.snapshot().Messages[1]
	if provider.callCount() != 1 || last.Role != "error" || last.Content != shelllocale.T("launcher-ai-model-no-pictures") {
		t.Errorf("asked about a picture it cannot see: %d calls, %+v", provider.callCount(), last)
	}
}

func TestEachProviderIsSentPicturesItsOwnWay(t *testing.T) {
	picture := filepath.Join(t.TempDir(), "a.png")
	if err := os.WriteFile(picture, []byte(pngHead+"one"), 0o600); err != nil {
		t.Fatal(err)
	}
	data := base64.StdEncoding.EncodeToString([]byte(pngHead + "one"))
	key := access.Typed("k")
	for _, c := range []struct {
		kind config.LauncherProviderType
		want string
	}{
		{config.ProviderAnthropic, `{"content":[{"source":{"data":"` + data + `","media_type":"image/png","type":"base64"},"type":"image"},{"text":"look","type":"text"}],"role":"user"}`},
		{config.ProviderOpenAI, `{"content":[{"text":"look","type":"text"},{"image_url":{"url":"data:image/png;base64,` + data + `"},"type":"image_url"}],"role":"user"}`},
		{config.ProviderOpenAICompat, `{"content":[{"text":"look","type":"text"},{"image_url":{"url":"data:image/png;base64,` + data + `"},"type":"image_url"}],"role":"user"}`},
		{config.ProviderGemini, `{"content":[{"data":"` + data + `","mime_type":"image/png","type":"image"},{"text":"look","type":"text"}],"type":"user_input"}`},
		{config.ProviderBedrock, `{"content":[{"image":{"format":"png","source":{"bytes":"` + data + `"}}},{"text":"look"}],"role":"user"}`},
		{config.ProviderOllama, `{"content":"look","images":["` + data + `"],"role":"user"}`},
	} {
		t.Run(string(c.kind), func(t *testing.T) {
			var got []string
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				var body struct {
					Messages []map[string]any `json:"messages"`
					Input    []map[string]any `json:"input"`
				}
				raw, err := io.ReadAll(r.Body)
				if err == nil {
					err = json.Unmarshal(raw, &body)
				}
				if err != nil {
					t.Error(err)
				}
				for _, m := range append(body.Messages, body.Input...) {
					out, err := json.Marshal(m)
					if err != nil {
						t.Error(err)
					}
					got = append(got, string(out))
				}
			}))
			defer srv.Close()
			p, err := newModelProvider(config.LauncherAIProvider{Type: c.kind, BaseURL: srv.URL, DefaultModel: "m"}, 0, key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.stream(t.Context(), []AIMessage{{Role: "user", Content: "look", Pictures: []string{picture}}}, nil, nil); !errors.Is(err, model.ErrTruncated) {
				t.Fatalf("a server that says nothing: %v", err)
			}
			if !slices.Equal(got, []string{c.want}) {
				t.Errorf("sent\n%s\nwant\n%s", got, c.want)
			}
			got = nil
			if _, err := p.stream(t.Context(), []AIMessage{{Role: "user", Pictures: []string{"/nowhere.png"}}}, nil, nil); !errors.Is(err, errAIPictureUnreadable) || got != nil {
				t.Errorf("a picture that is gone: %v, sent %q", err, got)
			}
		})
	}
}

func TestAPictureFileIsPickedInTheLauncher(t *testing.T) {
	index := newFakeIndex(&fileindex.Snapshot{Ready: true, Recent: []string{"/home/u/plot.png", "/home/u/notes.txt"}})
	files := NewFiles(Env{}, FilesConfig{Index: index, Home: "/home/u"})
	_, s, _ := pictureChat(t, config.LauncherAIConfig{}, echoing(), AIDeps{Files: files})
	level := s.ChoosePicture().(Push).Level
	p := level.Providers[0].(*pictureFiles)
	found := p.Search(asking("", 10))
	if len(found) != 1 || found[0].Entry.ID != "/home/u/plot.png" {
		t.Fatalf("the picture files are %+v", found)
	}
	if out := p.Actions(found[0].Entry)[0].Run(t.Context()); out != (Return{}) {
		t.Errorf("picking one answers %+v", out)
	}
	if got := attachedNow(s); !slices.Equal(got, []string{"/home/u/plot.png"}) {
		t.Errorf("attached %q", got)
	}

	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "more"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := entryTitles(p.Answer(dir + "/")); !slices.Equal(got, []string{"a.png", "more"}) {
		t.Errorf("a path typed lists %q", got)
	}
	p.files = NewFiles(Env{}, FilesConfig{})
	if got := p.Search(asking("", 10)); got != nil {
		t.Errorf("without an index %+v are found", got)
	}
}

func TestOnlyAPNGOrJPEGIsKept(t *testing.T) {
	store := NewAIChatStore(filepath.Join(t.TempDir(), "chats.json"), aiNow)
	if _, err := store.KeepPicture("c", []byte("text")); err == nil {
		t.Error("text is kept as a picture")
	}
	if _, err := NewAIChatStore("", aiNow).KeepPicture("c", []byte(pngHead)); err == nil {
		t.Error("a store with no directory keeps a picture")
	}
}
