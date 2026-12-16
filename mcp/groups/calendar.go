package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/calendar"
)

type CalendarAttendee struct {
	Name string `json:"name,omitempty"`
	Addr string `json:"addr,omitempty"`
}

type CalendarEvent struct {
	UID         string             `json:"uid"`
	Summary     string             `json:"summary"`
	Start       time.Time          `json:"start"`
	End         time.Time          `json:"end"`
	AllDay      bool               `json:"all_day,omitempty"`
	Location    string             `json:"location,omitempty"`
	Description string             `json:"description,omitempty"`
	URL         string             `json:"url,omitempty"`
	Calendar    string             `json:"calendar"`
	Color       string             `json:"color,omitempty"`
	Path        string             `json:"path,omitempty"`
	Attendees   []CalendarAttendee `json:"attendees,omitempty"`
}

type CalendarService interface {
	Between(context.Context, time.Time, time.Time) ([]calendar.Occurrence, error)
}

type CalendarGroup struct {
	svc CalendarService
}

func NewCalendarGroup(svc CalendarService) *CalendarGroup { return &CalendarGroup{svc: svc} }

func (g *CalendarGroup) Name() string              { return "calendar" }
func (g *CalendarGroup) Resources() []mcp.Resource { return nil }

const maxCalendarRange = 366 * 24 * time.Hour

func calendarEvents(items []calendar.Occurrence) []CalendarEvent {
	out := make([]CalendarEvent, len(items))
	for i, o := range items {
		ev := CalendarEvent{
			UID: o.UID, Summary: o.Summary, Start: o.Start, End: o.End, AllDay: o.AllDay,
			Location: o.Location, Description: o.Description, URL: o.URL, Calendar: o.Calendar,
			Color: o.Color, Path: o.Path,
		}
		for _, a := range o.Attendees {
			ev.Attendees = append(ev.Attendees, CalendarAttendee{Name: a.Name, Addr: a.Addr})
		}
		out[i] = ev
	}
	return out
}

func (g *CalendarGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "calendar.events", Description: "List calendar events overlapping a time range, expanded from the configured vdir calendars.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"from":  mcp.Str("Start time as RFC 3339; defaults to now"),
				"until": mcp.Str("End time as RFC 3339; defaults to seven days after from"),
				"limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor"),
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					From   string `json:"from"`
					Until  string `json:"until"`
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				from := time.Now()
				if a.From != "" {
					t, err := time.Parse(time.RFC3339, a.From)
					if err != nil {
						return mcp.Result{}, fmt.Errorf("from: %w", err)
					}
					from = t
				}
				until := from.AddDate(0, 0, 7)
				if a.Until != "" {
					t, err := time.Parse(time.RFC3339, a.Until)
					if err != nil {
						return mcp.Result{}, fmt.Errorf("until: %w", err)
					}
					until = t
				}
				if !until.After(from) {
					return mcp.Result{}, errors.New("until must be after from")
				}
				if until.Sub(from) > maxCalendarRange {
					return mcp.Result{}, errors.New("time range must be at most 366 days")
				}
				limit := capped(a.Limit, 50, 200)
				items, err := g.svc.Between(ctx, from, until)
				if err != nil {
					return mcp.Result{}, err
				}
				events := calendarEvents(items)
				page, err := pageSlice(events, limit, a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
	}
}
