package notifymodel

// RefHint is lys-shell's own senders' hint naming what a notification
// is about (a mail message), kept with it in the history: an action
// pressed on it, however late and after any restart, is answered from
// the reference rather than by a sender still waiting for it.
const RefHint = "x-lys-ref"

// DefaultActionID is the spec's body-click action.
const DefaultActionID = "default"

// LookActionID is the action lys-shell's own notifications offer to
// show what they tell of in Quick Look (a new mail).
const LookActionID = "quick-look"

// InlineReplyActionID is KDE's inline-reply action key: the card shows a
// reply field for it, and the reply comes back as NotificationReplied.
const InlineReplyActionID = "inline-reply"
