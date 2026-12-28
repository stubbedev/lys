package search

import (
	"context"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// aiChatSession is a chat a level shows and goes on with. It implements
// Chat.
type aiChatSession struct {
	ai       *AI
	provider *aiProviderEntry
	lvl      *Level

	// saving keeps saves in the order of what they save.
	saving sync.Mutex

	mu      sync.Mutex
	chat    AIChat
	turn    *aiTurn
	session ChatSession
	editing conversation.ID
	// attached go with the next message, numbered counts them.
	attached []conversation.Attachment
	numbered int
	watchers map[int]func()
	watched  int
}

// aiTurn is an answer under way: done closes once it is over.
type aiTurn struct {
	cancel  context.CancelFunc
	done    chan struct{}
	stopped bool
	text    string
	steps   []AIChatMessage
}

func newAIChatSession(ai *AI, provider *aiProviderEntry, chat AIChat) *aiChatSession {
	s := &aiChatSession{ai: ai, provider: provider, chat: chat, watchers: map[int]func(){}}
	s.lvl = &Level{
		Title:       shelllocale.T("launcher-ai-chat-title"),
		Placeholder: shelllocale.T("launcher-ai-chat-placeholder"),
		SubmitTitle: shelllocale.T("launcher-action-send"),
		Leave:       s.closeTools,
		Submit:      s.ask,
		Chat:        s,
		Providers:   []Provider{aiChatTurns{s: s}},
	}
	return s
}

// aiChatTurns answers what a chat still has to have answered while its
// level is open. It lists no rows.
type aiChatTurns struct{ s *aiChatSession }

func (aiChatTurns) Spec() Spec { return Spec{Section: SectionNone} }

func (aiChatTurns) Actions(Entry) []Action { return nil }

func (p aiChatTurns) Load(ctx context.Context, _ func([]Entry)) { p.s.run(ctx) }

func lastUserPrompt(chat AIChat) string {
	for _, m := range slices.Backward(chat.Messages) {
		if m.Role == "user" {
			return m.Content
		}
	}
	return ""
}

func (s *aiChatSession) backendSession(ctx context.Context) (ChatSession, error) {
	if s.provider == nil || s.provider.backend == nil {
		return nil, errAINoProvider
	}
	s.mu.Lock()
	if s.session != nil {
		sess := s.session
		s.mu.Unlock()
		return sess, nil
	}
	chatID, sessionID := s.chat.ID, s.chat.SessionID
	s.mu.Unlock()
	req := ChatStart{ChatID: chatID, Model: s.provider.model, Judge: s.ai.judge, WorkingDir: s.provider.workingDir}
	var sess ChatSession
	var err error
	if sessionID != "" && s.provider.backend.Capabilities().SessionResume {
		sess, err = s.provider.backend.Attach(ctx, sessionID, req)
	} else {
		sess, err = s.provider.backend.Start(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.session == nil {
		s.session = sess
		s.mu.Unlock()
		return sess, nil
	}
	existing := s.session
	s.mu.Unlock()
	sess.Close()
	return existing, nil
}

func (s *aiChatSession) closeTools() {
	s.mu.Lock()
	sess := s.session
	s.session = nil
	s.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
}

func (s *aiChatSession) pendingLocked() bool {
	return len(s.chat.Messages) > 0 && s.chat.Messages[len(s.chat.Messages)-1].Role == "user"
}

func (s *aiChatSession) snapshot() AIChat {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneChat(s.chat)
}

func (s *aiChatSession) save() {
	s.saving.Lock()
	defer s.saving.Unlock()
	s.ai.saveChat(s.snapshot())
}

// Watch implements Chat.
func (s *aiChatSession) Watch(changed func()) (stop func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.watched++
	id := s.watched
	s.watchers[id] = changed
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, id)
	}
}

func (s *aiChatSession) changed() {
	s.mu.Lock()
	watchers := slices.Collect(maps.Values(s.watchers))
	s.mu.Unlock()
	for _, changed := range watchers {
		changed()
	}
}

// Conversation implements Chat.
func (s *aiChatSession) Conversation() conversation.Conversation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conversationLocked()
}

func (s *aiChatSession) conversationLocked() conversation.Conversation {
	chat := s.chat
	growing := ""
	if s.turn != nil {
		chat.Messages = slices.Concat(chat.Messages, s.turn.steps)
		growing = s.turn.text
	}
	c := conversationOf(chat, s.provider)
	c.Editing, c.Attached = s.editing, slices.Clone(s.attached)
	if c.Answering = s.turn != nil || s.pendingLocked(); !c.Answering {
		settleCalls(c.Items)
		return c
	}
	if growing != "" || !callRunning(c.Items) {
		c.Items = append(c.Items, conversation.Item{
			ID: conversation.ID{Message: len(chat.Messages) + 1}, Body: conversation.Answered{Text: growing, State: conversation.Growing},
		})
	}
	return c
}

// EndEdit implements Chat.
func (s *aiChatSession) EndEdit() {
	s.mu.Lock()
	s.editing, s.attached = conversation.ID{}, nil
	s.mu.Unlock()
	s.changed()
}

// idle waits for a stopped turn to be over, and returns with s.mu held
// and no turn under way; false, without it held, for one that goes on.
func (s *aiChatSession) idle(ctx context.Context) bool {
	for {
		s.mu.Lock()
		t := s.turn
		if t == nil {
			return true
		}
		stopped := t.stopped
		s.mu.Unlock()
		if !stopped {
			return false
		}
		select {
		case <-t.done:
		case <-ctx.Done():
			return false
		}
	}
}

// ask adds text and the pictures attached to the chat, in place of the
// message being edited and all after it, and has it answered.
func (s *aiChatSession) ask(ctx context.Context, text string) Outcome {
	text = strings.TrimSpace(text)
	if text == "" && !s.hasAttached() {
		return Stay{}
	}
	if s.provider == nil {
		return Failed{Summary: shelllocale.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	if !s.idle(ctx) {
		return Stay{Message: shelllocale.T("launcher-ai-busy")}
	}
	asked := AIChatMessage{Role: "user", Content: text}
	for _, a := range s.attached {
		path, err := s.ai.chats.KeepPicture(s.chat.ID, a.Data)
		if err != nil {
			s.mu.Unlock()
			return Failed{Summary: shelllocale.T("launcher-ai-picture-unkept"), Err: err}
		}
		asked.Pictures = append(asked.Pictures, path)
	}
	s.attached = nil
	now := s.ai.now().UTC()
	if s.chat.Created.IsZero() {
		s.chat.Created = now
	}
	if edited := s.editing.Message; edited > 0 {
		if edited == 1 && s.chat.Title == askedTitle(s.chat.Messages[0]) {
			s.chat.Title = ""
		}
		s.chat.Messages = slices.Clip(s.chat.Messages[:edited-1])
		s.editing = conversation.ID{}
	}
	s.chat.Provider, s.chat.Model = s.provider.name, s.provider.model
	s.chat.Messages = append(s.chat.Messages, asked)
	if s.chat.Title == "" {
		s.chat.Title = askedTitle(asked)
	}
	s.chat.Updated = now
	s.mu.Unlock()
	s.save()
	s.changed()
	return Replace{Level: s.lvl}
}

// run has the chat's last message answered when it is one of the user's.
func (s *aiChatSession) run(ctx context.Context) {
	for {
		s.mu.Lock()
		if !s.pendingLocked() {
			s.mu.Unlock()
			return
		}
		if t := s.turn; t != nil {
			s.mu.Unlock()
			select {
			case <-t.done:
				continue
			case <-ctx.Done():
				return
			}
		}
		snap := cloneChat(s.chat)
		turnCtx, cancel := context.WithCancel(ctx)
		t := &aiTurn{cancel: cancel, done: make(chan struct{})}
		s.turn = t
		s.mu.Unlock()
		s.changed()
		result, err := s.send(turnCtx, snap, t)
		cancel()
		s.finish(ctx, t, result, err)
		return
	}
}

// send asks the backend to answer snap, t growing as it does.
func (s *aiChatSession) send(ctx context.Context, snap AIChat, t *aiTurn) (ChatResult, error) {
	messages, err := s.readable(chatMessages(snap))
	if err != nil {
		return ChatResult{}, err
	}
	s.provider.learnContext(ctx)
	fitted, _, err := fitChatMessages(messages, aiInputBudget(s.provider.contextLimit()))
	if err != nil {
		return ChatResult{}, err
	}
	sess, err := s.backendSession(ctx)
	if err != nil {
		return ChatResult{}, err
	}
	return sess.Send(ctx, ChatTurn{Messages: fitted, Tools: toolsAdded(snap.Messages), Prompt: lastUserPrompt(snap)}, func(ev ChatEvent) {
		s.mu.Lock()
		switch ev.Kind {
		case ChatEventText:
			t.text = ev.Text
		case ChatEventSteps:
			t.steps = ev.Steps
		}
		s.mu.Unlock()
		s.changed()
	})
}

// finish keeps what came of t: the answer, or what there was of it when it
// was stopped or failed, and why it failed. A turn the level's end cut short before
// any of its answer came keeps nothing, and is asked again when the chat
// opens next.
func (s *aiChatSession) finish(ctx context.Context, t *aiTurn, result ChatResult, err error) {
	s.mu.Lock()
	var kept []AIChatMessage
	switch {
	case err == nil:
		if result.SessionID != "" {
			s.chat.SessionID = result.SessionID
		}
		kept = append(cloneMessages(result.Steps), AIChatMessage{Role: "assistant", Content: result.Answer})
	case t.stopped || ctx.Err() != nil:
		if t.stopped || t.text != "" {
			kept = append(cloneMessages(answeredSteps(t.steps)), AIChatMessage{Role: "assistant", Content: t.text, Stopped: true})
		}
	default:
		log.Printf("launcher: AI request: %v", err)
		kept = cloneMessages(answeredSteps(t.steps))
		if t.text != "" {
			kept = append(kept, AIChatMessage{Role: "assistant", Content: t.text, Stopped: true})
		}
		kept = append(kept, AIChatMessage{Role: "error", Content: aiErrorText(err)})
	}
	if len(kept) > 0 {
		s.chat.Messages = append(s.chat.Messages, kept...)
		s.chat.Updated = s.ai.now().UTC()
	}
	s.turn = nil
	s.mu.Unlock()
	s.save()
	close(t.done)
	s.changed()
}

// answeredSteps are steps up to the first message with a call that has no
// result: a provider refuses a call it was never answered.
func answeredSteps(steps []AIChatMessage) []AIChatMessage {
	whole, open := 0, 0
	for i, m := range steps {
		open += len(m.ToolCalls)
		if m.Role == "tool" && m.Status != aiToolStatusRun {
			open--
		}
		if open == 0 {
			whole = i + 1
		}
	}
	return steps[:whole]
}

// Stop implements Chat.
func (s *aiChatSession) Stop() {
	s.mu.Lock()
	t, sess := s.turn, s.session
	if t == nil {
		s.mu.Unlock()
		return
	}
	t.stopped = true
	s.mu.Unlock()
	t.cancel()
	if sess != nil {
		sess.Cancel()
	}
}

// again asks the last message of the user up to the one numbered message
// once more, without what came after it.
func (s *aiChatSession) again(ctx context.Context, message int) Outcome {
	if !s.idle(ctx) {
		return Stay{Message: shelllocale.T("launcher-ai-busy")}
	}
	for message > 0 && s.chat.Messages[message-1].Role != "user" {
		message--
	}
	s.chat.Messages = slices.Clip(s.chat.Messages[:message])
	s.editing = conversation.ID{}
	s.mu.Unlock()
	s.save()
	s.changed()
	return LeaveActions{Then: Restart{}}
}

func (s *aiChatSession) edit(id conversation.ID, asked conversation.Asked) Outcome {
	pictures := make([][]byte, len(asked.Pictures))
	for i, path := range asked.Pictures {
		data, err := os.ReadFile(path) //nolint:gosec // a picture the chat store kept
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-picture-unreadable"), Err: err}
		}
		pictures[i] = data
	}
	s.mu.Lock()
	s.editing, s.attached = id, nil
	for _, data := range pictures {
		s.attachLocked(data)
	}
	s.mu.Unlock()
	s.changed()
	return SetQuery{Text: asked.Text}
}

// rewinds reports whether the chat can go back to before the message
// numbered message: not while it is answered, nor in a session the
// backend keeps, but for a turn that failed last, which it can have
// again.
func (s *aiChatSession) rewinds(message int, last bool) bool {
	if s.provider == nil || s.provider.backend == nil || s.turn != nil || s.pendingLocked() {
		return false
	}
	return !s.provider.backend.Capabilities().SessionResume || last && s.chat.Messages[message-1].Role == "error"
}

// Offer implements Chat.
func (s *aiChatSession) Offer(t conversation.Target) Offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.conversationLocked()
	offer := Offer{Title: c.Title, Actions: s.actions(c, t)}
	if text := c.Copied(t); t != (conversation.Target{}) && text != "" {
		offer.Title = chatTitle(text)
	}
	if c.Answering {
		stop := Action{Title: shelllocale.T("launcher-action-stop"), Icon: symbolic.Square, Run: func(context.Context) Outcome {
			s.Stop()
			return LeaveActions{}
		}}
		if t == (conversation.Target{}) {
			offer.Actions = slices.Insert(offer.Actions, 0, stop)
		} else {
			offer.Actions = append(offer.Actions, stop)
		}
	}
	return offer
}

func (s *aiChatSession) actions(c conversation.Conversation, t conversation.Target) []Action {
	if t.Part != nil {
		return s.partActions(t.Part)
	}
	if t.Item == (conversation.ID{}) {
		var whole []Action
		if c.LastAnswer() != "" {
			whole = append(takeOut(c.LastAnswer()), copyAction(shelllocale.T("launcher-action-copy-transcript"), renderTranscript(s.chat)))
		}
		if s.takesPictures() {
			whole = append(whole, Action{Title: shelllocale.T("launcher-ai-attach"), Icon: symbolic.Paperclip, Run: func(context.Context) Outcome {
				return LeaveActions{Then: s.ChoosePicture()}
			}})
		}
		return whole
	}
	it, ok := c.Item(t.Item)
	if !ok {
		return nil
	}
	message := it.ID.Message
	var rewind []Action
	again := func(title string) []Action {
		return []Action{{Title: title, Icon: symbolic.RotateCcw, Run: func(ctx context.Context) Outcome { return s.again(ctx, message) }}}
	}
	if message <= len(s.chat.Messages) && s.rewinds(message, message == len(s.chat.Messages)) {
		rewind = again(shelllocale.T("launcher-ai-ask-again"))
	}
	switch b := it.Body.(type) {
	case conversation.Asked:
		var copyAsked []Action
		if b.Text != "" {
			copyAsked = []Action{copyText(b.Text)}
		}
		if len(rewind) == 0 {
			return copyAsked
		}
		edit := Action{Title: shelllocale.T("launcher-action-edit"), Icon: symbolic.Pencil, Run: func(context.Context) Outcome { return s.edit(it.ID, b) }}
		return slices.Concat([]Action{edit}, rewind, copyAsked)
	case conversation.Answered:
		if b.Text == "" {
			return rewind
		}
		return append(takeOut(b.Text), rewind...)
	case conversation.ToolCall:
		if b.Result == "" {
			return nil
		}
		return []Action{copyText(b.Result)}
	case conversation.Failed:
		if len(rewind) > 0 {
			rewind = again(shelllocale.T("launcher-ai-retry"))
		}
		return append(rewind, copyText(b.Reason))
	}
	return nil
}

func copyText(text string) Action { return copyAction(shelllocale.T("launcher-action-copy"), text) }

// takeOut are what is done with text for another window.
func takeOut(text string) []Action {
	enter := func(context.Context) Outcome { return Type{Text: text} }
	return []Action{
		copyText(text),
		{Title: shelllocale.T("launcher-action-paste"), Icon: symbolic.Clipboard, Run: enter},
		{Title: shelllocale.T("launcher-action-replace-selection"), Icon: symbolic.CornerDownLeft, Run: enter},
	}
}

func (s *aiChatSession) partActions(p conversation.Part) []Action {
	switch p := p.(type) {
	case conversation.Code:
		return takeOut(p.Text)
	case conversation.Link:
		link := []Action{copyAction(shelllocale.T("launcher-action-copy-url"), p.Address)}
		if s.ai.open == nil || !opensFromChat(p.Address) {
			return link
		}
		return append([]Action{s.openAction(p.Address)}, link...)
	case conversation.Picture:
		if s.ai.open == nil || !strings.HasPrefix(p.Address, "/") {
			return nil
		}
		return []Action{s.openAction(p.Address)}
	}
	return nil
}

func (s *aiChatSession) openAction(target string) Action {
	return Action{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.ExternalLink, Run: func(context.Context) Outcome {
		if err := s.ai.open(target); err != nil {
			return failed(target, err)
		}
		return Close{}
	}}
}

// opensFromChat reports a link a model may have the user open: one to the
// web or to write a mail, never to a file or a program.
func opensFromChat(link string) bool {
	link = strings.ToLower(link)
	return slices.ContainsFunc([]string{urischeme.HTTP, urischeme.HTTPS, urischeme.Mailto}, func(scheme string) bool {
		return strings.HasPrefix(link, scheme)
	})
}
