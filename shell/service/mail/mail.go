package mail

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	notifyMax   = 5
	peekMax     = 5
	callTimeout = 10 * time.Second
	openTimeout = 30 * time.Second
	answerWait  = 30 * time.Minute
	eventQueue  = 64
	// burstMemory is how many bursts a press on one of their
	// notifications finds the others of, for Quick Look's arrows; a
	// press on an older one shows its message alone.
	burstMemory = 8
)

var (
	errNoAccount = errors.New("lys-mail serves no such account")
	errStopped   = errors.New("lys-mail left the session bus")
	// ErrMessageGone is a message lys-mail no longer holds.
	ErrMessageGone = errors.New("the message no longer exists")
	// ErrNoClient is lys-mail-client neither running nor activatable.
	ErrNoClient = errors.New("lys-mail-client is not installed")
)

// Event is what a Backend's watch reports.
type Event interface{ isEvent() }

type (
	// CountsChanged is lys-mail's CountsChanged signal.
	CountsChanged mailapi.CountsEvent
	// Arrived is lys-mail's NewMail signal.
	Arrived mailapi.NewMailEvent
	// AccountChanged is lys-mail's AccountChanged signal.
	AccountChanged mailapi.AccountEvent
	// Started is lys-mail taking its name on the bus.
	Started struct{}
	// Stopped is lys-mail releasing its name on the bus.
	Stopped struct{}
	// AccountsChanged is lys-mail's AccountsChanged signal.
	AccountsChanged mailapi.AccountsEvent
)

func (CountsChanged) isEvent()   {}
func (Arrived) isEvent()         {}
func (AccountChanged) isEvent()  {}
func (Started) isEvent()         {}
func (AccountsChanged) isEvent() {}
func (Stopped) isEvent()         {}

// Backend is lys-mail as the service reads it.
type Backend interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
	NewestUnread(ctx context.Context, account, folder string, limit uint32) ([]mailapi.Summary, error)
	MarkRead(ctx context.Context, ids []int64) error
	Archive(ctx context.Context, ids []int64) error
	Open(ctx context.Context, id int64, token string) error
	Envelope(ctx context.Context, id int64) (mailapi.Envelope, error)
	Watch(ctx context.Context, events chan<- Event) (stop func() error, err error)
}

// Note is one desktop notification's text and icon.
type Note struct {
	Summary string
	Body    string
	Icon    string
	// Ref names the message an offered note is about (RefOf), which
	// every press on it is answered from.
	Ref string
	// Lookable offers to show the message in Quick Look.
	Lookable bool
}

// Action is what the user did with a new-mail notification.
type Action uint8

// The actions a new-mail notification offers.
const (
	ActionOpen Action = iota
	ActionMarkRead
	ActionArchive
	// ActionLook shows the message in Quick Look, among the others of
	// its burst.
	ActionLook
)

// Notifier shows desktop notifications: Tell one without actions,
// Offer one with the new-mail actions, every press on which reaches
// Service.Pressed with the note's Ref, the key pressed and the
// activation token minted from it.
type Notifier interface {
	Tell(ctx context.Context, n Note) error
	Offer(ctx context.Context, n Note) error
}

// Contacts is lys-contacts, which new-mail notifications name senders from.
type Contacts interface {
	ByAddress(ctx context.Context, addresses []string) ([]contactsapi.Known, error)
}

// AccountUnread is one counted account: its name and icon, and the unread
// messages of its counted folders, or Err, why they cannot be counted.
// Peek is the newest of those messages, newest first and at most
// peekMax, and PeekErr why a folder's could not be read. SignIn is
// lys-mail waiting for the account to be signed in again; its stored
// mail still counts.
type AccountUnread struct {
	ID      string
	Name    string
	Icon    string
	Count   uint32
	Err     error
	SignIn  bool
	Peek    []mailapi.Summary
	PeekErr error
}

// State is the counted accounts in order, the total of those counted,
// and Err, every failure, nil when everything was counted.
type State struct {
	Accounts []AccountUnread
	Total    uint32
	Err      error
}

type tracked struct {
	id      string
	name    string
	icon    string
	folders []string
	unread  map[string]uint32
	peeks   map[string]peek
	err     error
	signIn  bool
}

func (a *tracked) setState(state mailapi.State, msg string) {
	a.err, a.signIn = accountError(a.id, state, msg), state == mailapi.StateSignIn
}

type peek struct {
	newest []mailapi.Summary
	err    error
}

func newTracked(id, name, icon string, folders []string) tracked {
	return tracked{id: id, name: name, icon: icon, folders: folders, unread: map[string]uint32{}, peeks: map[string]peek{}}
}

func (a tracked) count() uint32 {
	var n uint32
	for _, c := range a.unread {
		n += c
	}
	return n
}

func (a tracked) counts(folder string) bool { return slices.Contains(a.folders, folder) }

func (a tracked) peek() ([]mailapi.Summary, error) {
	var newest []mailapi.Summary
	errs := make([]error, 0, len(a.folders))
	for _, f := range a.folders {
		p := a.peeks[f]
		newest = append(newest, p.newest...)
		errs = append(errs, p.err)
	}
	slices.SortStableFunc(newest, func(x, y mailapi.Summary) int {
		return cmp.Or(cmp.Compare(y.Date, x.Date), cmp.Compare(y.ID, x.ID))
	})
	return newest[:min(len(newest), peekMax)], errors.Join(errs...)
}

// Service follows lys-mail's counts for the bar module and the dropdown,
// and notifies new mail.
type Service struct {
	cfg      config.MailConfig
	backend  Backend
	notifier Notifier
	contacts Contacts
	messages *i18n.Loader

	mu       sync.Mutex
	look     Looker
	bursts   [][]mailapi.Summary
	accounts []tracked
	err      error
	ticks    *feed.Tick
}

// New builds a service; Run starts it. A nil notifier never notifies;
// nil contacts name each sender as their message does.
func New(cfg config.MailConfig, backend Backend, notifier Notifier, contacts Contacts) *Service {
	return &Service{cfg: cfg, backend: backend, notifier: notifier, contacts: contacts, messages: shelllocale.Desktop(), ticks: feed.NewTick()}
}

// State is the latest counts.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{Accounts: make([]AccountUnread, len(s.accounts))}
	failures := []error{s.err}
	for i, a := range s.accounts {
		st.Accounts[i] = AccountUnread{ID: a.id, Name: a.name, Icon: a.icon, Err: a.err, SignIn: a.signIn}
		if a.err != nil {
			failures = append(failures, a.err)
			continue
		}
		st.Accounts[i].Count = a.count()
		st.Accounts[i].Peek, st.Accounts[i].PeekErr = a.peek()
		st.Total += st.Accounts[i].Count
	}
	st.Err = errors.Join(failures...)
	return st
}

// MarkRead marks message id read in lys-mail; the counts and peeks
// follow from the CountsChanged it sends.
func (s *Service) MarkRead(ctx context.Context, id int64) error {
	return s.backend.MarkRead(ctx, []int64{id})
}

// Archive moves message id to its account's archive folder in lys-mail;
// the counts and peeks follow from the CountsChanged it sends.
func (s *Service) Archive(ctx context.Context, id int64) error {
	return s.backend.Archive(ctx, []int64{id})
}

// Open shows message id in lys-mail-client, starting it through D-Bus
// activation, raised with the activation token. A message lys-mail no
// longer holds fails with ErrMessageGone, a client that cannot start
// with ErrNoClient.
func (s *Service) Open(ctx context.Context, id int64, token string) error {
	call, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	if err := s.backend.Open(call, id, token); err != nil {
		return fmt.Errorf("open message %d: %w", id, err)
	}
	return nil
}

// Looker shows burst, newest first as its notifications came, in
// Quick Look, at its message at; it is called off the UI loop.
type Looker func(burst []mailapi.Summary, at int)

// LookWith shows the messages whose notifications are asked to through
// look; until then, and with nil, the notifications offer no Quick
// Look.
func (s *Service) LookWith(look Looker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look = look
}

func (s *Service) looker() Looker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.look
}

// Reachable reports lys-mail read on the bus: false while it is not
// there or its accounts could not be listed.
func (s *Service) Reachable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err == nil && s.accounts != nil
}

// Subscribe ticks after every change; stop unregisters.
func (s *Service) Subscribe() (<-chan struct{}, func()) { return s.ticks.Subscribe() }

// Run follows lys-mail until ctx ends: it reads the counts once the watch
// is up, and again whenever lys-mail returns to the bus.
func (s *Service) Run(ctx context.Context) {
	events := make(chan Event, eventQueue)
	stop, err := s.backend.Watch(ctx, events)
	if err != nil {
		s.publish(nil, fmt.Errorf("follow lys-mail: %w", err))
		<-ctx.Done()
		return
	}
	defer func() {
		if err := stop(); err != nil {
			log.Printf("mail: stop following lys-mail: %v", err)
		}
	}()
	s.seed(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-events:
			s.handle(ctx, ev)
		}
	}
}

func (s *Service) handle(ctx context.Context, ev Event) {
	switch ev := ev.(type) {
	case Started:
		s.seed(ctx)
	case AccountsChanged:
		s.seedFrom(ctx, ev.Accounts)
	case Stopped:
		s.publish(nil, errStopped)
	case CountsChanged:
		if !s.counting(ev.Account, ev.Folder) {
			return
		}
		call, cancel := context.WithTimeout(ctx, callTimeout)
		p := s.readPeek(call, ev.Account, ev.Folder, ev.Unread)
		cancel()
		s.update(ev.Account, func(a *tracked) {
			a.unread[ev.Folder] = ev.Unread
			a.peeks[ev.Folder] = p
		})
	case AccountChanged:
		if !s.update(ev.Account, func(a *tracked) { a.setState(ev.State, ev.Error) }) && len(s.cfg.Accounts) == 0 {
			s.seed(ctx)
		}
	case Arrived:
		s.notify(ctx, ev)
	}
}

func (s *Service) counting(id, folder string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := slices.IndexFunc(s.accounts, func(a tracked) bool { return a.id == id })
	return at >= 0 && s.accounts[at].counts(folder)
}

func (s *Service) readPeek(ctx context.Context, account, folder string, unread uint32) peek {
	if unread == 0 {
		return peek{}
	}
	newest, err := s.backend.NewestUnread(ctx, account, folder, peekMax)
	if err != nil {
		log.Printf("mail: %v", err)
	}
	return peek{newest: newest, err: err}
}

func (s *Service) update(id string, change func(*tracked)) bool {
	s.mu.Lock()
	at := slices.IndexFunc(s.accounts, func(a tracked) bool { return a.id == id })
	if at >= 0 {
		change(&s.accounts[at])
	}
	s.mu.Unlock()
	if at >= 0 {
		feed.Notify(s.ticks)
	}
	return at >= 0
}

func (s *Service) publish(accounts []tracked, err error) {
	if err != nil {
		log.Printf("mail: %v", err)
	}
	s.mu.Lock()
	s.accounts, s.err = accounts, err
	s.mu.Unlock()
	feed.Notify(s.ticks)
}

func accountError(id string, state mailapi.State, msg string) error {
	if state != mailapi.StateFailed {
		return nil
	}
	return fmt.Errorf("account %s: %s", id, msg)
}

func (s *Service) seed(ctx context.Context) {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	listed, err := s.backend.Accounts(call)
	if err != nil {
		s.publish(nil, err)
		return
	}
	s.count(call, listed)
}

func (s *Service) seedFrom(ctx context.Context, listed []mailapi.Account) {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s.count(call, listed)
}

func (s *Service) count(call context.Context, listed []mailapi.Account) {
	accounts := s.track(listed)
	for i := range accounts {
		a := &accounts[i]
		if errors.Is(a.err, errNoAccount) {
			continue
		}
		folders, err := s.backend.Folders(call, a.id)
		if err != nil {
			a.err = errors.Join(a.err, err)
			continue
		}
		for _, f := range folders {
			if a.counts(f.Name) {
				a.unread[f.Name] = f.Unread
				a.peeks[f.Name] = s.readPeek(call, a.id, f.Name, f.Unread)
			}
		}
	}
	s.publish(accounts, nil)
}

func (s *Service) track(listed []mailapi.Account) []tracked {
	byID := func(id string) (mailapi.Account, bool) {
		at := slices.IndexFunc(listed, func(a mailapi.Account) bool { return a.ID == id })
		if at < 0 {
			return mailapi.Account{}, false
		}
		return listed[at], true
	}
	if len(s.cfg.Accounts) == 0 {
		out := make([]tracked, len(listed))
		for i, a := range listed {
			out[i] = newTracked(a.ID, a.Name, s.cfg.IconName, []string{mailapi.Inbox})
			out[i].setState(a.State, a.Error)
		}
		return out
	}
	out := make([]tracked, len(s.cfg.Accounts))
	for i, c := range s.cfg.Accounts {
		out[i] = newTracked(c.ID, c.ID, c.ResolvedIcon(), c.Folders)
		a, ok := byID(c.ID)
		if !ok {
			out[i].err = fmt.Errorf("account %s: %w", c.ID, errNoAccount)
			continue
		}
		out[i].name = a.Name
		out[i].setState(a.State, a.Error)
	}
	return out
}

type arrival struct {
	summary mailapi.Summary
	icon    string
	sender  string
	subject string
	message int64
	count   uint32
	new     uint32
}

func (s *Service) notify(ctx context.Context, ev Arrived) {
	if !s.cfg.Notify || s.notifier == nil || len(ev.Messages) == 0 {
		return
	}
	s.mu.Lock()
	at := slices.IndexFunc(s.accounts, func(a tracked) bool { return a.id == ev.Account && a.counts(ev.Folder) })
	var account tracked
	if at >= 0 {
		account = s.accounts[at]
	}
	total := account.count()
	s.mu.Unlock()
	if at < 0 {
		return
	}
	items := s.named(ctx, s.batch(account, ev.Messages, total))
	burst := make([]mailapi.Summary, 0, len(items))
	for _, item := range items {
		if item.message != 0 {
			burst = append(burst, item.summary)
		}
	}
	s.remember(burst)
	lookable := s.looker() != nil
	for _, item := range items {
		n := Note{
			Summary: renderNotification(s.cfg.NotifySummary, item),
			Body:    renderNotification(s.cfg.NotifyBody, item),
			Icon:    notifyIconArg(item.icon),
		}
		if item.message == 0 {
			go s.tell(ctx, n)
			continue
		}
		n.Lookable, n.Ref = lookable, RefOf(item.message)
		go s.offer(ctx, n)
	}
}

// remember keeps burst for the presses on its notifications, dropping
// the oldest past burstMemory.
func (s *Service) remember(burst []mailapi.Summary) {
	if len(burst) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bursts = append(s.bursts, burst)
	if over := len(s.bursts) - burstMemory; over > 0 {
		s.bursts = slices.Delete(s.bursts, 0, over)
	}
}

// burstOf is the remembered burst holding message id and where in it,
// false when none does.
func (s *Service) burstOf(id int64) ([]mailapi.Summary, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, burst := range slices.Backward(s.bursts) {
		if at := slices.IndexFunc(burst, func(m mailapi.Summary) bool { return m.ID == id }); at >= 0 {
			return burst, at, true
		}
	}
	return nil, 0, false
}

// refPrefix starts the Ref of a note about a message, its id following.
const refPrefix = "lys-mail:message:"

// RefOf is the notification reference of message id.
func RefOf(id int64) string { return refPrefix + strconv.FormatInt(id, 10) }

func messageOf(ref string) (int64, error) {
	digits, ok := strings.CutPrefix(ref, refPrefix)
	if !ok {
		return 0, fmt.Errorf("%q names no mail message", ref)
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q names no mail message: %w", ref, err)
	}
	return id, nil
}

func (s *Service) tell(ctx context.Context, n Note) {
	if err := s.notifier.Tell(ctx, n); err != nil {
		log.Printf("mail: notify %q: %v", n.Summary, err)
	}
}

func (s *Service) offer(ctx context.Context, n Note) {
	if err := s.notifier.Offer(ctx, n); err != nil {
		log.Printf("mail: notify %s: %v", n.Ref, err)
	}
}

// Pressed answers the action key pressed on the notification about
// ref, however long ago it was posted: off the caller's goroutine,
// which it never blocks, logging what fails.
func (s *Service) Pressed(ref, key, token string) {
	go func() {
		if err := s.answer(context.Background(), ref, key, token); err != nil {
			log.Printf("mail: the notification %s: %v", ref, err)
		}
	}()
}

func (s *Service) answer(ctx context.Context, ref, key, token string) error {
	id, err := messageOf(ref)
	if err != nil {
		return err
	}
	action, err := actionOf(key)
	if err != nil {
		return err
	}
	switch action {
	case ActionOpen:
		return s.Open(ctx, id, token)
	case ActionMarkRead:
		return bounded(ctx, id, s.MarkRead)
	case ActionArchive:
		return bounded(ctx, id, s.Archive)
	case ActionLook:
		return s.lookAt(ctx, id)
	}
	return fmt.Errorf("%w: %q", errNotOffered, key)
}

// lookAt shows message id in Quick Look among the others of its burst,
// or alone, as lys-mail tells of it, once its burst is forgotten.
func (s *Service) lookAt(ctx context.Context, id int64) error {
	look := s.looker()
	if look == nil {
		return fmt.Errorf("show message %d in Quick Look: no Quick Look", id)
	}
	if burst, at, ok := s.burstOf(id); ok {
		look(burst, at)
		return nil
	}
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	e, err := s.backend.Envelope(call, id)
	if err != nil {
		return fmt.Errorf("show message %d in Quick Look: %w", id, err)
	}
	look([]mailapi.Summary{summaryOf(e)}, 0)
	return nil
}

// summaryOf is what a message list tells of the message e describes.
func summaryOf(e mailapi.Envelope) mailapi.Summary {
	return mailapi.Summary{ID: e.ID, Thread: e.Thread, Date: e.Date, Account: e.Account, Folder: e.Folder, FromName: e.From.Name, FromAddr: e.From.Addr, Subject: e.Subject, Flags: e.Flags}
}

func bounded(ctx context.Context, id int64, do func(context.Context, int64) error) error {
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return do(call, id)
}

func (s *Service) batch(account tracked, messages []mailapi.Summary, total uint32) []arrival {
	newest := slices.SortedStableFunc(slices.Values(messages), func(a, b mailapi.Summary) int { return cmp.Compare(b.Date, a.Date) })
	arrived := intconv.Clamp[uint32](len(newest))
	shown := newest
	if len(newest) > notifyMax {
		shown = newest[:notifyMax-1]
	}
	out := make([]arrival, 0, notifyMax)
	for _, m := range shown {
		out = append(out, arrival{summary: m, icon: account.icon, sender: cmp.Or(m.FromName, m.FromAddr), subject: m.Subject, message: m.ID, count: total, new: arrived})
	}
	if rest := len(newest) - len(shown); rest > 0 {
		more := intconv.Clamp[uint32](rest)
		out = append(out, arrival{
			icon:    account.icon,
			sender:  account.name,
			subject: s.messages.Get("mail-notification-arrived", i18n.Int("new", int64(more)), i18n.Int("count", int64(total))),
			count:   total,
			new:     more,
		})
	}
	return out
}

// named is items, each message's sender named as the contact holding
// their address calls them. An address no contact holds, or a book that
// cannot be read, keeps the name the message gives, and the failure is
// logged.
func (s *Service) named(ctx context.Context, items []arrival) []arrival {
	if s.contacts == nil {
		return items
	}
	senders := make([]string, 0, len(items))
	for _, item := range items {
		if item.message != 0 {
			senders = append(senders, item.summary.FromAddr)
		}
	}
	if len(senders) == 0 {
		return items
	}
	call, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	found, err := s.contacts.ByAddress(call, senders)
	if err != nil {
		if !errors.Is(err, dbusx.ErrNotRunning) {
			log.Printf("mail: name the senders %q from the contacts: %v", senders, err)
		}
		return items
	}
	names := make(map[string]string, len(found))
	for _, k := range found {
		names[k.Address] = k.Summary.Name
	}
	for i, item := range items {
		if name := names[item.summary.FromAddr]; item.message != 0 && name != "" {
			items[i].sender = name
		}
	}
	return items
}

func renderNotification(format string, m arrival) string {
	return jinja.ReplaceVars(format, notificationVars(m))
}

func notificationVars(m arrival) map[string]string {
	return map[string]string{
		"sender": m.sender, "subject": m.subject,
		"count": strconv.FormatUint(uint64(m.count), 10), "new": strconv.FormatUint(uint64(m.new), 10),
	}
}

func notifyIconArg(icon string) string {
	registry, err := icons.NewRegistry()
	if err != nil {
		return icon
	}
	path := filepath.Join(registry.IconsDir(), icon+".svg")
	if _, err := os.Stat(path); err != nil {
		return icon
	}
	return path
}
