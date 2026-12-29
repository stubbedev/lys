package msgraph

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// Calendar is the events of a calendar, a series and what is otherwise at
// single times of it in one item. It implements itemsync.Partial.
type Calendar struct {
	items  restsync.Items
	client *Client
	shape  eventShape
	// path is the calendar's, and follows whether Microsoft tells its
	// changes.
	path    []string
	follows bool
}

// Calendar is the calendar col, as Calendars lists it.
func (c *Client) Calendar(col Collection) *Calendar {
	shape := eventShape{zones: c.zones, owner: col.Owner, fields: c.zones.eventFields(col.Owner)}
	path := []string{pathMe, pathCalendars, col.ID, pathEvents}
	return &Calendar{
		client: c, shape: shape, path: path, follows: col.Default,
		items: restsync.Items{
			Client: c.http, URL: c.at(nil, slices.Clone(path)...), Header: preferences(), ETag: fieldETag, Shape: shape,
			Query: url.Values{
				paramSelect: {eventProperties + ",exceptionOccurrences,cancelledOccurrences"}, paramExpand: {"exceptionOccurrences"},
			}.Encode(),
		},
	}
}

// eventProperties are the properties of an event that are asked for.
const eventProperties = "id,type,seriesMasterId,iCalUId,createdDateTime,lastModifiedDateTime,subject,body,start,end,originalStartTimeZone," +
	"originalEndTimeZone,isAllDay,recurrence,location,categories,showAs,sensitivity,importance,isCancelled,isOnlineMeeting,onlineMeeting,isReminderOn," +
	"reminderMinutesBeforeStart,organizer,attendees,responseStatus,originalStart"

// Microsoft tells the changes of a calendar between two days alone, single
// times of a series among them. What is outside is noticed when everything
// is looked through; the days move on with it.
const (
	followedBefore = 30 * 24 * time.Hour
	followedAfter  = 180 * 24 * time.Hour
)

// Changes implements itemsync.Remote.
func (r *Calendar) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	if !r.follows {
		return r.all(ctx, listedToken)
	}
	if since == "" {
		return r.lookThrough(ctx)
	}
	last, ok := restsync.ParseLook(since)
	if !ok {
		return itemsync.Changes{}, itemsync.ErrToken
	}
	if last.Stale(r.client.now()) {
		return r.lookThrough(ctx)
	}
	refs, removed, next, err := r.changed(ctx, last.From)
	switch {
	case err != nil:
		return itemsync.Changes{}, err
	case removed:
		return r.lookThrough(ctx)
	}
	return r.reread(ctx, refs, restsync.Look{Through: last.Through, From: next}.Token())
}

// lookThrough tells of every event. Where the changes go on is asked first,
// so that one made meanwhile is told again.
func (r *Calendar) lookThrough(ctx context.Context) (itemsync.Changes, error) {
	now := r.client.now().UTC()
	last, err := r.client.each(ctx, r.client.at(url.Values{
		"startDateTime": {now.Add(-followedBefore).Format(time.RFC3339)}, "endDateTime": {now.Add(followedAfter).Format(time.RFC3339)},
	}, pathMe, "calendarView", pathDelta), func(json.RawMessage) error { return nil })
	if err != nil {
		return itemsync.Changes{}, err
	}
	if last.Delta == "" {
		return itemsync.Changes{}, errNoLink
	}
	return r.all(ctx, restsync.Look{Through: now, From: last.Delta}.Token())
}

// all lists every event. A series is read again for its exceptions, which
// no list has.
func (r *Calendar) all(ctx context.Context, next itemsync.Token) (itemsync.Changes, error) {
	out := itemsync.Changes{Complete: true, Next: next}
	var series []itemsync.Ref
	u := r.client.at(url.Values{paramSelect: {eventProperties}, paramTop: {strconv.Itoa(pageSize)}}, slices.Clone(r.path)...)
	_, err := r.client.each(ctx, u, func(value json.RawMessage) error {
		h, err := r.held(value)
		if err != nil {
			return err
		}
		if h.Type == seriesMaster {
			series = append(series, h.Ref)
			return nil
		}
		item, err := r.items.Item(h.Resource)
		if err != nil {
			return err
		}
		out.Changed = append(out.Changed, listed(item))
		return nil
	})
	if err != nil {
		return itemsync.Changes{}, err
	}
	items, err := r.Fetch(ctx, series)
	for _, item := range items {
		out.Changed = append(out.Changed, listed(item))
	}
	return out, err
}

// changed are the events that changed since link, a series for any of its
// times, and whether something was removed: a single time that is does not
// say of which series it was.
func (r *Calendar) changed(ctx context.Context, link string) (refs []itemsync.Ref, removed bool, next string, err error) {
	for {
		p, err := r.client.follow(ctx, link)
		if err != nil {
			return nil, false, "", err
		}
		for _, value := range p.Value {
			var c change
			if err := json.Unmarshal(value, &c); err != nil {
				return nil, false, "", fmt.Errorf("read what changed: %w", err)
			}
			removed = removed || c.Removed != nil
			if ref := itemsync.Ref(cmp.Or(c.SeriesMasterID, c.ID)); !slices.Contains(refs, ref) {
				refs = append(refs, ref)
			}
		}
		if p.Next != "" {
			link = p.Next
			continue
		}
		if p.Delta == "" {
			return nil, false, "", errNoLink
		}
		return refs, removed, p.Delta, nil
	}
}

// reread tells of the events at refs as they are now.
func (r *Calendar) reread(ctx context.Context, refs []itemsync.Ref, next itemsync.Token) (itemsync.Changes, error) {
	out := itemsync.Changes{Next: next}
	items, err := r.Fetch(ctx, refs)
	if err != nil {
		return itemsync.Changes{}, err
	}
	there := map[itemsync.Ref]bool{}
	for _, item := range items {
		there[item.Ref] = true
		out.Changed = append(out.Changed, listed(item))
	}
	for _, ref := range refs {
		if !there[ref] {
			out.Removed = append(out.Removed, ref)
		}
	}
	return out, nil
}

// heldEvent is an event as the server has it.
type heldEvent struct {
	event
	restsync.Resource
}

// held reads a resource. The version of a series is that of all its
// exceptions too.
func (r *Calendar) held(value json.RawMessage) (heldEvent, error) {
	var h heldEvent
	if err := json.Unmarshal(value, &h.event); err != nil {
		return heldEvent{}, fmt.Errorf("read an event: %w", err)
	}
	h.Resource = restsync.Resource{Ref: itemsync.Ref(h.ID), ETag: h.version(), JSON: value}
	return h, nil
}

func (e event) version() itemsync.ETag {
	if len(e.Exceptions)+len(e.Cancelled) == 0 {
		return itemsync.ETag(e.ETag)
	}
	parts := slices.Clone(e.Cancelled)
	for _, x := range e.Exceptions {
		parts = append(parts, x.ID+" "+x.ETag)
	}
	slices.Sort(parts)
	sum := sha256.Sum256([]byte(strings.Join(append(parts, e.ETag), "\n")))
	return itemsync.ETag(hex.EncodeToString(sum[:]))
}

// Fetch implements itemsync.Remote.
func (r *Calendar) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	us := make([]*url.URL, len(refs))
	for i, ref := range refs {
		us[i] = r.items.Whence(ref)
	}
	values, err := r.client.read(ctx, us)
	if err != nil {
		return nil, err
	}
	out := make([]itemsync.Item, 0, len(values))
	for _, value := range values {
		if value == nil {
			continue
		}
		h, err := r.held(value)
		if err != nil {
			return nil, err
		}
		item, err := r.items.Item(h.Resource)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// get reads the event at ref.
func (r *Calendar) get(ctx context.Context, ref itemsync.Ref) (heldEvent, error) {
	found, err := r.items.Get(ctx, ref)
	if err != nil {
		return heldEvent{}, err
	}
	return r.held(found.JSON)
}

// A series is made in several requests, and the end of its name says how far
// it is: unfinished while it lacks exceptions, and has no guests, for
// Microsoft writes to them at every change; inviting once its own are told,
// and those of single times are not.
const (
	unfinished = " unfinished"
	inviting   = " inviting"
)

// under are the events that were made for name, by the name they have by now.
func (r *Calendar) under(ctx context.Context, name itemsync.Name) (map[string][]itemsync.Ref, error) {
	out := map[string][]itemsync.Ref{}
	err := r.client.search(ctx, r.items.URL, name, func(value json.RawMessage) error {
		var m marked
		if err := json.Unmarshal(value, &m); err != nil {
			return fmt.Errorf("read an event: %w", err)
		}
		out[m.name()] = append(out[m.name()], itemsync.Ref(m.ID))
		return nil
	})
	return out, err
}

// Find implements itemsync.Remote. A series that is unfinished is taken away,
// for it to be made again: the answer to what it lacks would otherwise be
// that it was taken out there.
func (r *Calendar) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	found, err := r.under(ctx, name)
	if err != nil {
		return nil, err
	}
	for _, ref := range found[string(name)+unfinished] {
		if err := r.items.Drop(ctx, itemsync.Stamp{Ref: ref}); err != nil && !errors.Is(err, itemsync.ErrGone) {
			return nil, fmt.Errorf("take away an unfinished series: %w", err)
		}
	}
	items, err := r.Fetch(ctx, found[string(name)])
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// Create implements itemsync.Remote.
func (r *Calendar) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	want, err := r.shape.parse(c)
	if err != nil {
		return itemsync.Item{}, restsync.Refused(err)
	}
	if len(want.instead)+len(want.master.Except) > 0 {
		return r.createSeries(ctx, name, want, c)
	}
	made, err := r.begin(ctx, want.master, name, "")
	if err != nil {
		return itemsync.Item{}, err
	}
	return r.items.Kept(made.Resource, c)
}

// begin makes an event for name, whose name ends in state.
func (r *Calendar) begin(ctx context.Context, e ical.Entry, name itemsync.Name, state string) (heldEvent, error) {
	props, err := r.shape.fields.All(e)
	if err != nil {
		return heldEvent{}, err
	}
	props["transactionId"] = string(name)
	named(props, string(name)+state)
	made, err := r.items.Make(ctx, props)
	if err != nil {
		return heldEvent{}, err
	}
	return r.held(made.JSON)
}

// createSeries makes a series with exceptions. Its guests hear of it once it
// is whole, and then those of single times that have others.
func (r *Calendar) createSeries(ctx context.Context, name itemsync.Name, want series, c itemsync.Content) (itemsync.Item, error) {
	all := invited(want.master, r.shape.owner)
	others := slices.DeleteFunc(slices.Clone(want.instead), func(e ical.Entry) bool { return slices.Equal(invited(e, r.shape.owner), all) })
	var ref itemsync.Ref
	if len(others) > 0 {
		begun, err := r.under(ctx, name)
		if err != nil {
			return itemsync.Item{}, err
		}
		if at := begun[string(name)+inviting]; len(at) > 0 {
			ref = at[0]
		}
	}
	if ref == "" {
		alone := want.unattended()
		h, err := r.begin(ctx, alone.master, name, unfinished)
		if err != nil {
			return itemsync.Item{}, err
		}
		if err := r.except(ctx, h, alone); err != nil {
			return itemsync.Item{}, err
		}
		state := ""
		if len(others) > 0 {
			state = inviting
		}
		whole := restsync.Props{}
		if len(all) > 0 {
			whole[fieldAttendees] = all
		}
		named(whole, string(name)+state)
		if _, err := r.items.Patch(ctx, restsync.Resource{Ref: h.Ref}, whole); err != nil {
			return itemsync.Item{}, err
		}
		ref = h.Ref
	}
	if len(others) > 0 {
		h, err := r.get(ctx, ref)
		if err != nil {
			return itemsync.Item{}, err
		}
		for _, e := range others {
			if err := r.instead(ctx, h, e); err != nil {
				return itemsync.Item{}, err
			}
		}
		done := restsync.Props{}
		named(done, string(name))
		if _, err := r.items.Patch(ctx, restsync.Resource{Ref: ref}, done); err != nil {
			return itemsync.Item{}, err
		}
	}
	return r.now(ctx, ref, c)
}

// now is the event at ref, which c was made to be, as the server has it by
// now.
func (r *Calendar) now(ctx context.Context, ref itemsync.Ref, c itemsync.Content) (itemsync.Item, error) {
	h, err := r.get(ctx, ref)
	if err != nil {
		return itemsync.Item{}, fmt.Errorf("read back an event: %w", err)
	}
	return r.items.Kept(h.Resource, c)
}

// current is the event at a version, ErrConflict for one at another.
func (r *Calendar) current(ctx context.Context, at itemsync.Stamp) (heldEvent, error) {
	h, err := r.get(ctx, at.Ref)
	if err != nil {
		return heldEvent{}, err
	}
	return h, restsync.At(h.Stamp, at)
}

// Replace implements itemsync.Remote.
func (r *Calendar) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	h, err := r.current(ctx, at)
	if err != nil {
		return itemsync.Item{}, err
	}
	want, err := r.shape.parse(c)
	if err != nil {
		return itemsync.Item{}, restsync.Refused(err)
	}
	was, err := r.shape.entry(h.event)
	if err != nil {
		return itemsync.Item{}, err
	}
	if err := r.restorable(h, want); err != nil {
		return itemsync.Item{}, err
	}
	props, err := r.shape.fields.Changed(was, want.master)
	if err != nil {
		return itemsync.Item{}, err
	}
	if err := r.keepMeeting(ctx, h.event, props); err != nil {
		return itemsync.Item{}, err
	}
	if len(props) > 0 {
		stamp := itemsync.Stamp{Ref: h.Ref, ETag: itemsync.ETag(h.event.ETag)}
		if _, err := r.items.Patch(ctx, restsync.Resource{Stamp: stamp}, props); err != nil {
			return itemsync.Item{}, err
		}
	}
	answer := answerOf(want.master, r.shape.owner)
	if answer != "" && answer != answerOf(was, r.shape.owner) && h.Response.Response != organizing {
		if err := r.answer(ctx, h.Ref, answer); err != nil {
			return itemsync.Item{}, err
		}
		// An invitation that is declined leaves the calendar, which the
		// next look at the server tells.
		if answer == ical.Declined {
			return itemsync.Item{Ref: h.Ref, ETag: h.Stamp.ETag, Content: c}, nil
		}
	}
	if want.master.Repeats() {
		// Exceptions do not outlive a series that is moved.
		if h, err = r.get(ctx, h.Ref); err != nil {
			return itemsync.Item{}, err
		}
		if err := r.except(ctx, h, want); err != nil {
			return itemsync.Item{}, err
		}
	}
	return r.now(ctx, h.Ref, c)
}

// actions are what answers an invitation.
var actions = words[ical.Answer]{{ical.Tentative, "tentativelyAccept"}, {ical.Accepted, "accept"}, {ical.Declined, "decline"}}

// answer tells the organizer of the event at ref what the user answers.
func (r *Calendar) answer(ctx context.Context, ref itemsync.Ref, answer ical.Answer) error {
	action, ok := actions.told(answer)
	if !ok {
		return restsync.Refused(fmt.Errorf("there is no way to answer %s", answer))
	}
	request := r.items.Request(http.MethodPost, r.items.At(ref).JoinPath(action))
	return restsync.Meaning(restsync.Send(ctx, r.client.http, request, map[string]bool{"sendResponse": true}, nil))
}

// Delete implements itemsync.Remote.
func (r *Calendar) Delete(ctx context.Context, at itemsync.Stamp) error {
	h, err := r.current(ctx, at)
	if err != nil {
		return err
	}
	return r.items.Drop(ctx, itemsync.Stamp{Ref: h.Ref, ETag: itemsync.ETag(h.event.ETag)})
}

// Whole implements itemsync.Partial.
func (r *Calendar) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	return r.items.Whole(kept, got)
}

var errTakenOut = errors.New("a time that was taken out of a series cannot be put back at Microsoft")

// restorable refuses to have a series again at a time it is not, while it
// stays where it is.
func (r *Calendar) restorable(h heldEvent, want series) error {
	was, err := r.shape.seriesOf(h.event)
	if err != nil {
		return err
	}
	moved, err := r.shape.moved(was.master, want.master)
	if err != nil || moved {
		return err
	}
	for _, m := range was.master.Except {
		if want.master.Repeats() && !want.excepts(m) {
			return restsync.Refused(fmt.Errorf("%w: %s", errTakenOut, m.Time.Format(time.DateOnly)))
		}
	}
	return nil
}

// except has the series h be, at single times, what want has it.
func (r *Calendar) except(ctx context.Context, h heldEvent, want series) error {
	held, err := r.shape.seriesOf(h.event)
	if err != nil {
		return err
	}
	for _, m := range want.master.Except {
		if held.excepts(m) {
			continue
		}
		at, found, err := r.instance(ctx, h, m)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		if err := r.items.Drop(ctx, itemsync.Stamp{Ref: itemsync.Ref(at.ID)}); err != nil && !errors.Is(err, itemsync.ErrGone) {
			return fmt.Errorf("take a time out of a series: %w", err)
		}
	}
	wanted := slices.Clone(want.instead)
	for _, e := range held.instead {
		if want.at(e.RecurrenceID) == nil && !want.excepts(e.RecurrenceID) {
			wanted = append(wanted, want.usual(e.RecurrenceID))
		}
	}
	for _, e := range wanted {
		if err := r.instead(ctx, h, e); err != nil {
			return err
		}
	}
	return nil
}

// instead has the series h be e at the time that e is instead of.
func (r *Calendar) instead(ctx context.Context, h heldEvent, e ical.Entry) error {
	at, found, err := r.instance(ctx, h, e.RecurrenceID)
	if err != nil {
		return err
	}
	if !found {
		return restsync.Refused(fmt.Errorf("the series is not at %s", e.RecurrenceID.Time))
	}
	was, err := r.shape.entry(at)
	if err != nil {
		return err
	}
	props, err := r.shape.fields.Changed(was, e)
	if err != nil {
		return err
	}
	if err := r.keepMeeting(ctx, at, props); err != nil {
		return err
	}
	if _, err := r.items.Patch(ctx, restsync.Resource{Ref: itemsync.Ref(at.ID), ETag: itemsync.ETag(at.ETag)}, props); err != nil {
		return fmt.Errorf("change a single time of a series: %w", err)
	}
	return nil
}

// instance is the series h at the time m, false for one it is not at.
func (r *Calendar) instance(ctx context.Context, h heldEvent, m ical.Moment) (event, bool, error) {
	when := original(m, r.client.zones.reader)
	for _, e := range h.Exceptions {
		if e.OriginalStart.Equal(when) {
			return e, true, nil
		}
	}
	u := r.items.At(h.Ref).JoinPath("instances")
	u.RawQuery = url.Values{
		"startDateTime": {when.Format(time.RFC3339)}, "endDateTime": {when.Add(time.Minute).Format(time.RFC3339)}, paramSelect: {eventProperties},
	}.Encode()
	var found event
	_, err := r.client.each(ctx, u, func(value json.RawMessage) error {
		var e event
		if err := json.Unmarshal(value, &e); err != nil {
			return fmt.Errorf("read a time of a series: %w", err)
		}
		if e.OriginalStart.Equal(when) {
			found = e
		}
		return nil
	})
	return found, found.ID != "", restsync.Meaning(err)
}

// original is a time of a series as originalStart has it: a day at its
// midnight in UTC.
func original(m ical.Moment, reader *time.Location) time.Time {
	if m.Kind == ical.Floating {
		return m.In(reader).UTC()
	}
	return m.Time.UTC()
}

// series is an event, or one that repeats with what it is instead at single
// times.
type series struct {
	master  ical.Entry
	instead []ical.Entry
	reader  *time.Location
}

func (s series) same(a, b ical.Moment) bool {
	return original(a, s.reader).Equal(original(b, s.reader))
}

// excepts reports a time that the series is not at.
func (s series) excepts(m ical.Moment) bool {
	return slices.ContainsFunc(s.master.Except, func(x ical.Moment) bool { return s.same(x, m) })
}

// at is what the series is instead at m, nil for nothing.
func (s series) at(m ical.Moment) *ical.Entry {
	for i, e := range s.instead {
		if s.same(e.RecurrenceID, m) {
			return &s.instead[i]
		}
	}
	return nil
}

// usual is what the series is at m where nothing is said of that.
func (s series) usual(m ical.Moment) ical.Entry {
	e := s.master
	e.Rule, e.Except, e.RecurrenceID = nil, nil, m
	long := endOf(s.master).Time.Sub(s.master.Start.Time)
	e.Start = m
	e.End = ical.Moment{Time: m.Time.Add(long), Kind: m.Kind}
	return e
}

// unattended is the series with nobody invited to it.
func (s series) unattended() series {
	s.master.Attendees = nil
	s.instead = slices.Clone(s.instead)
	for i := range s.instead {
		s.instead[i].Attendees = nil
	}
	return s
}

// eventShape is events as iCalendar and as Microsoft has them. It implements
// restsync.Shape for what is not said of single times.
type eventShape struct {
	zones  *zones
	owner  string
	fields eventFields
}

// product is who writes the calendars.
const product = "-//lys//msgraph//EN"

var (
	errEntries = errors.New("an item is one event, or one series with its exceptions")
	errOnwards = errors.New("a series that is another from some time on has to be two for Microsoft")
)

// parse reads content.
func (s eventShape) parse(c itemsync.Content) (series, error) {
	cal, err := ical.Read([]byte(c.Data), s.zones.reader)
	if err != nil {
		return series{}, err
	}
	out := series{reader: s.zones.reader}
	entries := cal.Entries()
	masters := 0
	for _, e := range entries {
		switch {
		case e.Err != nil:
			return series{}, e.Err
		case e.Type != ical.Event || e.UID != entries[0].UID:
			return series{}, errEntries
		case e.ThisAndFuture:
			return series{}, errOnwards
		case e.RecurrenceID.IsZero() || len(entries) == 1:
			out.master = e
			masters++
		default:
			out.instead = append(out.instead, e)
		}
	}
	if masters != 1 {
		return series{}, errEntries
	}
	return out, nil
}

// format writes content.
func (s eventShape) format(all series) (itemsync.Content, error) {
	return ical.Item(product, s.zones.reader, append([]ical.Entry{all.master}, all.instead...)...)
}

// entry reads one event.
func (s eventShape) entry(r event) (ical.Entry, error) {
	e := ical.Entry{UID: cmp.Or(r.ICalUID, r.ID), Stamp: r.Modified, Created: r.Created, Modified: r.Modified}
	if r.Meeting != nil {
		e.URL = r.Meeting.JoinURL
	}
	return e, s.fields.Read(&e, r)
}

// seriesOf reads an event with what is said of single times.
func (s eventShape) seriesOf(r event) (series, error) {
	out := series{reader: s.zones.reader}
	var err error
	if out.master, err = s.entry(r); err != nil {
		return series{}, err
	}
	for _, id := range r.Cancelled {
		day, err := time.Parse(time.DateOnly, id[max(0, len(id)-len(time.DateOnly)):])
		if err != nil {
			return series{}, fmt.Errorf("read a time that a series is not: %w", err)
		}
		out.master.Except = append(out.master.Except, onDay(out.master.Start, day))
	}
	for _, x := range r.Exceptions {
		e, err := s.entry(x)
		if err != nil {
			return series{}, err
		}
		e.UID, e.Rule = out.master.UID, nil
		if out.master.Start.Kind == ical.Day {
			e.RecurrenceID = ical.DayOf(x.OriginalStart.UTC())
		} else {
			e.RecurrenceID = ical.At(x.OriginalStart.In(out.master.Start.Time.Location()))
		}
		out.instead = append(out.instead, e)
	}
	slices.SortStableFunc(out.instead, func(a, b ical.Entry) int { return a.RecurrenceID.Time.Compare(b.RecurrenceID.Time) })
	return out, nil
}

// moved reports that a series is at other times now.
func (s eventShape) moved(was, now ical.Entry) (bool, error) {
	before, err := s.zones.recurrenceOf(was)
	if err != nil {
		return false, err
	}
	after, err := s.zones.recurrenceOf(now)
	if err != nil {
		return false, restsync.Refused(err)
	}
	same := before == nil && after == nil || before != nil && after != nil && before.equal(*after)
	return !same || !was.Start.Equal(now.Start), nil
}

func (s eventShape) read(resource json.RawMessage) (series, error) {
	var r event
	if err := json.Unmarshal(resource, &r); err != nil {
		return series{}, err
	}
	return s.seriesOf(r)
}

// Read implements restsync.Shape.
func (s eventShape) Read(resource json.RawMessage) (itemsync.Content, error) {
	all, err := s.read(resource)
	if err != nil {
		return itemsync.Content{}, err
	}
	return s.format(all)
}

// Write implements restsync.Shape.
func (s eventShape) Write(c itemsync.Content) (restsync.Props, error) {
	want, err := s.parse(c)
	if err != nil {
		return nil, restsync.Refused(err)
	}
	return s.fields.All(want.master)
}

// Change implements restsync.Shape.
func (s eventShape) Change(resource json.RawMessage, c itemsync.Content) (restsync.Props, error) {
	was, err := s.read(resource)
	if err != nil {
		return nil, err
	}
	want, err := s.parse(c)
	if err != nil {
		return nil, restsync.Refused(err)
	}
	return s.fields.Changed(was.master, want.master)
}

// Whole implements restsync.Shape.
func (s eventShape) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	return restsync.Whole(kept, got, s.parse, s.adopt, s.format), false
}

// adopt has kept say what got does.
func (s eventShape) adopt(kept *series, got series) (changed bool, err error) {
	if changed, err = s.fields.Adopt(&kept.master, got.master); err != nil {
		return false, err
	}
	covers := func(a, b series) bool {
		return !slices.ContainsFunc(b.master.Except, func(m ical.Moment) bool { return !a.excepts(m) })
	}
	if !covers(*kept, got) || !covers(got, *kept) {
		kept.master.Except, changed = got.master.Except, true
	}
	instead := make([]ical.Entry, len(got.instead))
	for i, e := range got.instead {
		had := kept.at(e.RecurrenceID)
		if had == nil {
			e.UID = kept.master.UID
			instead[i], changed = e, true
			continue
		}
		instead[i] = *had
		other, err := s.fields.Adopt(&instead[i], e)
		if err != nil {
			return false, err
		}
		changed = changed || other
	}
	changed = changed || len(instead) != len(kept.instead)
	kept.instead = instead
	return changed, nil
}
