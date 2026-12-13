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
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	notifyMax   = 5
	callTimeout = 10 * time.Second
	eventQueue  = 64
)

var (
	errNoAccount = errors.New("lys-mail serves no such account")
	errStopped   = errors.New("lys-mail left the session bus")
)

// Event is what a Backend's watch reports.
type Event interface{ isEvent() }

type (
	countsChanged  mailapi.CountsEvent
	mailArrived    mailapi.NewMailEvent
	accountChanged mailapi.AccountEvent
	started        struct{}
	stopped        struct{}
)

func (countsChanged) isEvent()  {}
func (mailArrived) isEvent()    {}
func (accountChanged) isEvent() {}
func (started) isEvent()        {}
func (stopped) isEvent()        {}

// Backend is lys-mail as the service reads it.
type Backend interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
	Watch(ctx context.Context, events chan<- Event) (stop func() error, err error)
}

// Notifier fires one desktop notification, fire-and-forget.
type Notifier interface {
	Notify(summary, body, icon, click string)
}

// AccountUnread is one counted account: its name and icon, and the unread
// messages of its counted folders, or Err, why they cannot be counted.
type AccountUnread struct {
	ID    string
	Name  string
	Icon  string
	Count uint32
	Err   error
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
	err     error
}

func (a tracked) count() uint32 {
	var n uint32
	for _, c := range a.unread {
		n += c
	}
	return n
}

func (a tracked) counts(folder string) bool { return slices.Contains(a.folders, folder) }

// Service follows lys-mail's counts for the bar module and the dropdown,
// and notifies new mail.
type Service struct {
	cfg      config.MailConfig
	backend  Backend
	notifier Notifier
	messages *i18n.Loader

	mu       sync.Mutex
	accounts []tracked
	err      error
	ticks    *feed.Tick
}

// New builds a service; Run starts it. A nil notifier never notifies.
func New(cfg config.MailConfig, backend Backend, notifier Notifier) *Service {
	return &Service{cfg: cfg, backend: backend, notifier: notifier, messages: i18n.Shell(), ticks: feed.NewTick()}
}

// State is the latest counts.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{Accounts: make([]AccountUnread, len(s.accounts))}
	failures := []error{s.err}
	for i, a := range s.accounts {
		st.Accounts[i] = AccountUnread{ID: a.id, Name: a.name, Icon: a.icon, Err: a.err}
		if a.err != nil {
			failures = append(failures, a.err)
			continue
		}
		st.Accounts[i].Count = a.count()
		st.Total += st.Accounts[i].Count
	}
	st.Err = errors.Join(failures...)
	return st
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
	case started:
		s.seed(ctx)
	case stopped:
		s.publish(nil, errStopped)
	case countsChanged:
		s.update(ev.Account, func(a *tracked) {
			if a.counts(ev.Folder) {
				a.unread[ev.Folder] = ev.Unread
			}
		})
	case accountChanged:
		if !s.update(ev.Account, func(a *tracked) { a.err = accountError(ev.Account, ev.State, ev.Error) }) && len(s.cfg.Accounts) == 0 {
			s.seed(ctx)
		}
	case mailArrived:
		s.notify(ev)
	}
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

func accountError(id, state, msg string) error {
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
			out[i] = tracked{id: a.ID, name: a.Name, icon: s.cfg.IconName, folders: []string{mailapi.Inbox}, unread: map[string]uint32{}, err: accountError(a.ID, a.State, a.Error)}
		}
		return out
	}
	out := make([]tracked, len(s.cfg.Accounts))
	for i, c := range s.cfg.Accounts {
		out[i] = tracked{id: c.ID, name: c.ID, icon: c.ResolvedIcon(), folders: c.Folders, unread: map[string]uint32{}}
		a, ok := byID(c.ID)
		if !ok {
			out[i].err = fmt.Errorf("account %s: %w", c.ID, errNoAccount)
			continue
		}
		out[i].name, out[i].err = a.Name, accountError(a.ID, a.State, a.Error)
	}
	return out
}

type arrival struct {
	icon    string
	sender  string
	subject string
	thread  string
	count   uint32
	new     uint32
}

func (s *Service) notify(ev mailArrived) {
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
	for _, item := range s.batch(account, ev.Messages, total) {
		s.notifier.Notify(
			renderNotification(s.cfg.NotifySummary, item),
			renderNotification(s.cfg.NotifyBody, item),
			notifyIconArg(item.icon),
			clickCommand(s.cfg.NotifyClick, item),
		)
	}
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
		out = append(out, arrival{icon: account.icon, sender: cmp.Or(m.FromName, m.FromAddr), subject: m.Subject, thread: strconv.FormatInt(m.Thread, 10), count: total, new: arrived})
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

func renderNotification(format string, m arrival) string {
	return jinja.ReplaceVars(format, notificationVars(m))
}

func clickCommand(format string, m arrival) string {
	if format == "" || m.thread == "" {
		return ""
	}
	return jinja.ReplaceVars(format, map[string]string{"thread": m.thread})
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
