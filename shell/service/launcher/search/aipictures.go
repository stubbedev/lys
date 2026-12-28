package search

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// PictureSource is where a picture to attach comes from: a PictureFile or
// PictureData.
type PictureSource interface{ pictureSource() }

type (
	// PictureFile is a picture file, by its path.
	PictureFile string
	// PictureData is a picture file's bytes, as pasted or dropped.
	PictureData []byte
)

func (PictureFile) pictureSource() {}
func (PictureData) pictureSource() {}

// PictureReader reads pictures to send.
type PictureReader interface {
	// Named reports whether a file named name is a picture.
	Named(name string) bool
	// Read is the picture from holds as a PNG or a JPEG, upright, of a size
	// models read and with nothing else its file told, such as where it was
	// taken.
	Read(ctx context.Context, from PictureSource) ([]byte, error)
}

// aiPictureNote stands for a picture in what a model reads without it.
const aiPictureNote = "picture not shown"

// withPictureNotes is text after a line in brackets saying note for each of
// n pictures.
func withPictureNotes(text string, n int, note string) string {
	if n == 0 {
		return text
	}
	return strings.TrimSpace(strings.Repeat("["+note+"]\n", n) + text)
}

// askedTitle is the title a chat gets from m, its first message.
func askedTitle(m AIChatMessage) string {
	if m.Content == "" {
		return shelllocale.T("launcher-ai-picture")
	}
	return chatTitle(m.Content)
}

// sentPicture is a picture as a request carries it, data in base64.
type sentPicture struct{ mime, data string }

func readSentPicture(path string) (sentPicture, error) {
	data, err := os.ReadFile(path) //nolint:gosec // a picture the chat store kept
	if err != nil {
		return sentPicture{}, fmt.Errorf("%w: %w", errAIPictureUnreadable, err)
	}
	return sentPicture{mime: http.DetectContentType(data), data: base64.StdEncoding.EncodeToString(data)}, nil
}

func (s *aiChatSession) takesPictures() bool {
	return s.ai.pictures != nil && s.provider != nil && s.provider.backend != nil && s.provider.backend.Capabilities().Pictures
}

// readable is messages for what answers the chat: one that takes no
// pictures is told of those of earlier messages, and is not asked about
// one it would not see.
func (s *aiChatSession) readable(messages []AIMessage) ([]AIMessage, error) {
	if s.provider == nil || s.provider.backend == nil || s.provider.backend.Capabilities().Pictures {
		return messages, nil
	}
	for i := range messages {
		m := &messages[i]
		if len(m.Pictures) == 0 {
			continue
		}
		if i == len(messages)-1 {
			return nil, errAINoPictures
		}
		m.Content, m.Pictures = withPictureNotes(m.Content, len(m.Pictures), aiPictureNote), nil
	}
	return messages, nil
}

func (s *aiChatSession) hasAttached() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.attached) > 0
}

func (s *aiChatSession) attachLocked(data []byte) {
	s.numbered++
	s.attached = append(s.attached, conversation.Attachment{ID: s.numbered, Data: data})
}

func (s *aiChatSession) refusePictures() Outcome {
	return Stay{Message: shelllocale.T("launcher-ai-no-pictures", i18n.Str("provider", providerLabel(s.snapshot(), s.provider)))}
}

// Attach implements Chat.
func (s *aiChatSession) Attach(ctx context.Context, from []PictureSource) Outcome {
	if !s.takesPictures() {
		return s.refusePictures()
	}
	for _, source := range from {
		data, err := s.ai.pictures.Read(ctx, source)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-picture-unreadable"), Err: err}
		}
		s.mu.Lock()
		s.attachLocked(data)
		s.mu.Unlock()
		s.changed()
	}
	return Stay{}
}

// Detach implements Chat.
func (s *aiChatSession) Detach(id int) {
	s.mu.Lock()
	s.attached = slices.DeleteFunc(slices.Clone(s.attached), func(a conversation.Attachment) bool { return a.ID == id })
	s.mu.Unlock()
	s.changed()
}

// ChoosePicture implements Chat.
func (s *aiChatSession) ChoosePicture() Outcome {
	if !s.takesPictures() {
		return s.refusePictures()
	}
	return Push{Level: &Level{
		Title:       shelllocale.T("launcher-ai-attach"),
		Placeholder: shelllocale.T("launcher-ai-attach-placeholder"),
		Providers:   []Provider{&pictureFiles{files: s.ai.files, named: s.ai.pictures.Named, picked: s.attachPicked, kinds: map[string]bool{}}},
	}}
}

func (s *aiChatSession) attachPicked(ctx context.Context, path string) Outcome {
	if out, ok := s.Attach(ctx, []PictureSource{PictureFile(path)}).(Failed); ok {
		return out
	}
	return Return{}
}

// pictureFiles are the files source's files that are pictures, to pick one.
type pictureFiles struct {
	files  *Files
	named  func(name string) bool
	picked func(ctx context.Context, path string) Outcome
	// kinds keeps which extensions are a picture's.
	kinds map[string]bool
}

// Spec implements Provider.
func (*pictureFiles) Spec() Spec { return Spec{Section: SectionFiles} }

// Load implements Loader.
func (p *pictureFiles) Load(ctx context.Context, publish func([]Entry)) {
	if p.files.cfg.Index != nil {
		p.files.Load(ctx, publish)
	}
}

func (p *pictureFiles) isPicture(name string) bool {
	ext := filepath.Ext(name)
	if ext == "" {
		return false
	}
	is, known := p.kinds[ext]
	if !known {
		is = p.named(name)
		p.kinds[ext] = is
	}
	return is
}

// Search implements Searcher.
func (p *pictureFiles) Search(ask Ask) []Found {
	if p.files.cfg.Index == nil {
		return nil
	}
	return p.files.find(ask, pictureJudge{fileJudge: p.files.judge(ask), isPicture: p.isPicture})
}

// Answer implements Answerer: a path typed lists its folder's pictures and
// folders.
func (p *pictureFiles) Answer(query string) []Entry {
	return p.files.list(query, func(name string, dir bool) bool { return dir || p.isPicture(name) })
}

// Actions implements Provider.
func (p *pictureFiles) Actions(e Entry) []Action {
	d, ok := e.Data.(*fileData)
	if !ok {
		return nil
	}
	if d.dir {
		return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Folder, Run: func(context.Context) Outcome { return SetQuery{Text: e.Completion} }}}
	}
	return []Action{{Title: shelllocale.T("launcher-ai-attach"), Icon: symbolic.Paperclip, Run: func(ctx context.Context) Outcome { return p.picked(ctx, d.path) }}}
}

// pictureJudge finds the pictures among the files its judge does.
type pictureJudge struct {
	fileJudge
	isPicture func(name string) bool
}

func (j pictureJudge) score(f *foundFile) (int32, bool) {
	if f.Dir || !j.isPicture(f.Name) {
		return 0, false
	}
	return j.fileJudge.score(f)
}
