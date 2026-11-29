package permissions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// UsedApps is the frontend's OpenURI table (open-uri.c's
// OPEN_URI_PERMISSION_TABLE): an entry per content type, giving each
// requesting app the choice it made last for that type.
const UsedApps Table = "desktop-used-apps"

// HostApp is the app id the frontend gives a host app it cannot name:
// one neither started in an app-*.scope unit nor registered through the
// host Registry, which is every app a lys session starts.
const HostApp = ""

// defaultThreshold is open-uri.c's DEFAULT_THRESHOLD: how many times in
// a row a requester picks one handler before the frontend opens it
// without asking, unless the entry names another threshold.
const defaultThreshold = 3

// errNotFound is the store's answer to a lookup of an entry it lacks.
const errNotFound = "org.freedesktop.portal.Error.NotFound"

// choice is a requester's remembered choice for a content type: the
// handler's app id (its desktop id without .desktop), how many times
// in a row it was picked, and the count from which the frontend opens
// it without asking.
type choice struct {
	handler   string
	count     int
	threshold int
}

// parseChoice reads a requester's permissions in a UsedApps entry as
// open-uri.c's parse_permissions does: the handler and its count, then
// the threshold, defaultThreshold when missing or blank. Without a
// handler and a count there is no choice.
func parseChoice(perms []string) (choice, bool) {
	if len(perms) < 2 {
		return choice{}, false
	}
	c := choice{handler: perms[0], count: atoi(perms[1]), threshold: defaultThreshold}
	if len(perms) > 2 && strings.TrimSpace(perms[2]) != "" {
		c.threshold = atoi(perms[2])
	}
	return c, true
}

// permissions is c as the frontend stores it: handler, count and
// threshold.
func (c choice) permissions() []string {
	return []string{c.handler, strconv.Itoa(c.count), strconv.Itoa(c.threshold)}
}

// remembered is the choice of handler the frontend's own repeated-pick
// path settles on for a requester whose permissions were perms: the
// count at the threshold, the threshold the requester had kept.
func remembered(handler string, perms []string) choice {
	threshold := defaultThreshold
	if prior, ok := parseChoice(perms); ok {
		threshold = prior.threshold
	}
	return choice{handler: handler, count: threshold, threshold: threshold}
}

// atoi is C's atoi: leading spaces, a sign, the digits up to the first
// other byte; 0 without digits.
func atoi(s string) int {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0
	}
	return n
}

// RememberHandler makes handler (an app id) the remembered choice for
// each of contentTypes of requester, of HostApp and of every requester
// the types' entries already remember, as the frontend writes a handler
// picked as often as its threshold: the frontend's OpenURI then opens
// it without asking. Each requester keeps its threshold, and each
// entry its data. A bus without a permission store has no frontend
// remembering choices, so there is nothing to write.
func (s Store) RememberHandler(ctx context.Context, handler string, contentTypes []string, requester string) error {
	entries, stored, err := s.usedApps(ctx, contentTypes)
	if err != nil || !stored {
		return err
	}
	var calls []*dbus.Call
	var what []string
	for i, perms := range entries {
		requesters := []string{requester, HostApp}
		for app := range perms {
			requesters = append(requesters, app)
		}
		slices.Sort(requesters)
		for _, app := range slices.Compact(requesters) {
			calls = append(calls, s.obj().GoWithContext(ctx, StoreIface+".SetPermission", 0, make(chan *dbus.Call, 1),
				string(UsedApps), true, contentTypes[i], app, remembered(handler, perms[app]).permissions()))
			what = append(what, fmt.Sprintf("remember %s for %q's %s", handler, app, contentTypes[i]))
		}
	}
	return awaitAll(calls, what)
}

// ForgetHandlers drops every requester's remembered choice for each of
// contentTypes, so the frontend asks again; the entries' data (the
// user's always-ask) stays. A bus without a permission store has
// nothing to forget.
func (s Store) ForgetHandlers(ctx context.Context, contentTypes []string) error {
	entries, stored, err := s.usedApps(ctx, contentTypes)
	if err != nil || !stored {
		return err
	}
	var calls []*dbus.Call
	var what []string
	for i, perms := range entries {
		apps := make([]string, 0, len(perms))
		for app := range perms {
			apps = append(apps, app)
		}
		slices.Sort(apps)
		for _, app := range apps {
			calls = append(calls, s.obj().GoWithContext(ctx, StoreIface+".DeletePermission", 0, make(chan *dbus.Call, 1),
				string(UsedApps), contentTypes[i], app))
			what = append(what, fmt.Sprintf("forget %q's choice for %s", app, contentTypes[i]))
		}
	}
	return awaitAll(calls, what)
}

// usedApps is each of contentTypes' UsedApps permissions, by requester,
// looked up together; a type without an entry has none. stored is
// false when no permission store is on the bus.
func (s Store) usedApps(ctx context.Context, contentTypes []string) (entries []map[string][]string, stored bool, err error) {
	calls := make([]*dbus.Call, len(contentTypes))
	for i, t := range contentTypes {
		calls[i] = s.obj().GoWithContext(ctx, StoreIface+".Lookup", 0, make(chan *dbus.Call, 1), string(UsedApps), t)
	}
	entries = make([]map[string][]string, len(contentTypes))
	stored = true
	var errs []error
	for i, c := range calls {
		<-c.Done
		var data dbus.Variant
		err := c.Store(&entries[i], &data)
		if err == nil {
			continue
		}
		if dbusErr, ok := errors.AsType[dbus.Error](err); ok && dbusErr.Name == errNotFound {
			entries[i] = nil
			continue
		}
		if dbusx.Unowned(err) {
			stored = false
			continue
		}
		errs = append(errs, fmt.Errorf("look up %s in the permission store's %s table: %w", contentTypes[i], UsedApps, err))
	}
	return entries, stored, errors.Join(errs...)
}

// awaitAll waits for every call and joins their errors, each prefixed
// by what the call did.
func awaitAll(calls []*dbus.Call, what []string) error {
	var errs []error
	for i, c := range calls {
		<-c.Done
		if c.Err != nil {
			errs = append(errs, fmt.Errorf("%s in the permission store: %w", what[i], c.Err))
		}
	}
	return errors.Join(errs...)
}
