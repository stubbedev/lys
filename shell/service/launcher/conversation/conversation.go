// Package conversation is a chat as the launcher shows it: what was
// asked, answered, called and failed, with what a transcript may not
// repeat already masked. It knows no provider and no storage.
package conversation

import (
	"slices"
	"strconv"
)

// ID names an item of a conversation, the same while the conversation
// goes on: its message, counted from one, and for a tool call which of
// the message's calls it is, counted from one. The zero ID names none.
type ID struct{ Message, Call int }

// String is the ID as one word.
func (id ID) String() string { return strconv.Itoa(id.Message) + "." + strconv.Itoa(id.Call) }

// Conversation is a chat at one moment.
type Conversation struct {
	Title string
	// Provider is what answers, with its model.
	Provider string
	Context  Context
	Items    []Item
	// Answering is a turn under way.
	Answering bool
	// Attached are the pictures the next message is sent with.
	Attached []Attachment
	// Editing is the message the next one sent replaces, the zero ID for
	// none.
	Editing ID
}

// Attachment is a picture to be sent, an encoded one, by a number of its
// own in the conversation.
type Attachment struct {
	ID   int
	Data []byte
}

// Context is how much of what the model reads the conversation takes, in
// tokens, and how many of its oldest messages are sent summarized.
type Context struct{ Used, Budget, Trimmed int }

// Exceeded reports a conversation too long to send.
func (c Context) Exceeded() bool { return c.Used > c.Budget }

// Item is one thing in a conversation. Items are deeply equal when they
// show alike.
type Item struct {
	ID   ID
	Body Body
}

// Body is what an Item is: Asked, Answered, ToolCall or Failed.
type Body interface {
	// Copied is the text a copy of the item is.
	Copied() string
	body()
}

type (
	// Asked is a message of the user, with the paths of the pictures sent
	// with it.
	Asked struct {
		Text     string
		Pictures []string
	}
	// Answered is an answer, in Markdown.
	Answered struct {
		Text  string
		State AnswerState
	}
	// ToolCall is a call the model made: Arguments and Result as a
	// transcript may repeat them.
	ToolCall struct {
		Name, Arguments, Result string
		State                   CallState
	}
	// Failed is a turn that failed, and why.
	Failed struct{ Reason string }
)

// AnswerState is how far an answer is.
type AnswerState uint8

// An answer is whole, still growing, or was stopped.
const (
	Whole AnswerState = iota
	Growing
	Stopped
)

// CallState is how a tool call went.
type CallState uint8

// A call is running, succeeded or failed.
const (
	CallRunning CallState = iota
	CallSucceeded
	CallFailed
)

// Copied implements Body.
func (b Asked) Copied() string { return b.Text }

// Copied implements Body.
func (b Answered) Copied() string { return b.Text }

// Copied implements Body.
func (b ToolCall) Copied() string { return b.Result }

// Copied implements Body.
func (b Failed) Copied() string { return b.Reason }

func (Asked) body()    {}
func (Answered) body() {}
func (ToolCall) body() {}
func (Failed) body()   {}

// Part is something within an item to act on by itself: Code, Picture or
// Link.
type Part interface {
	// Copied is the text a copy of the part is.
	Copied() string
	part()
}

type (
	// Code is a block of code.
	Code struct{ Text string }
	// Picture is a picture by its address.
	Picture struct{ Address string }
	// Link is a link by its address.
	Link struct{ Address string }
)

// Copied implements Part.
func (p Code) Copied() string { return p.Text }

// Copied implements Part.
func (p Picture) Copied() string { return p.Address }

// Copied implements Part.
func (p Link) Copied() string { return p.Address }

func (Code) part()    {}
func (Picture) part() {}
func (Link) part()    {}

// Target is what an action is about: the part of an item, the item when
// Part is nil, or the whole conversation when Item is the zero ID.
type Target struct {
	Item ID
	Part Part
}

// Item is the item id names, false when there is none.
func (c Conversation) Item(id ID) (Item, bool) {
	for _, it := range c.Items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// LastAnswer is the text of the last answer that has any, "" without one.
func (c Conversation) LastAnswer() string {
	for _, it := range slices.Backward(c.Items) {
		if a, ok := it.Body.(Answered); ok && a.Text != "" {
			return a.Text
		}
	}
	return ""
}

// Copied is the text a copy of what t names is, "" for nothing to copy:
// the last answer for the whole conversation.
func (c Conversation) Copied(t Target) string {
	if t.Part != nil {
		return t.Part.Copied()
	}
	if t.Item == (ID{}) {
		return c.LastAnswer()
	}
	it, ok := c.Item(t.Item)
	if !ok {
		return ""
	}
	return it.Body.Copied()
}
