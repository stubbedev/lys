package mail

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/mail/answer"
)

type Arrived struct {
	Message

	Folder string `json:"folder"`
}

func (a Arrived) view() op.Document {
	return op.Answer(op.Count(a.ID), op.Time(a.Date.Local()), op.Text(answer.DisplayName(a.From)), op.Text(a.Subject),
		op.Text(a.Account+"/"+a.Folder).In(op.Muted))
}

func watch(on op.Service[mailbox]) op.Operation {
	return op.Watch(on, op.WatchSpec[mailbox, op.None, Arrived]{
		Verb:     "watch",
		Summary:  locale.Key("mail-watch"),
		Examples: []op.Example{{Args: "--json", Does: locale.Key("mail-watch-example-1")}},
		Run: func(ctx context.Context, m mailbox, _ op.None) iter.Seq2[Arrived, error] {
			return func(yield func(Arrived, error) bool) {
				for event, err := range m.NewMail(ctx) {
					if err != nil {
						yield(Arrived{}, err)
						return
					}
					for _, summary := range event.Messages {
						if !yield(Arrived{Message: messageOf(summary), Folder: event.Folder}, nil) {
							return
						}
					}
				}
			}
		},
		View: Arrived.view,
	})
}

type Unread struct {
	Account string `json:"account"`
	Folder  string `json:"folder"`
	Unread  uint32 `json:"unread"`
}

func watchUnread(on op.Service[mailbox]) op.Operation {
	return op.Watch(on, op.WatchSpec[mailbox, op.None, Unread]{
		Verb:    "watch-unread",
		Summary: locale.Key("mail-watch-unread"),
		Help:    locale.Key("mail-watch-unread-help"),
		Run: func(ctx context.Context, m mailbox, _ op.None) iter.Seq2[Unread, error] {
			return func(yield func(Unread, error) bool) {
				for event, err := range m.Counts(ctx) {
					if !yield(Unread(event), err) || err != nil {
						return
					}
				}
			}
		},
		View: func(u Unread) op.Document {
			return op.Answer(op.Count(u.Unread), op.Text(u.Account+"/"+u.Folder))
		},
	})
}
