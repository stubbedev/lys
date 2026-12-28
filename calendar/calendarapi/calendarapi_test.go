package calendarapi

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

func location(t *testing.T, name string) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

func TestAMomentCrossesTheBus(t *testing.T) {
	copenhagen, tokyo := location(t, "Europe/Copenhagen"), location(t, "Asia/Tokyo")
	at := time.Date(2026, 7, 1, 9, 30, 0, 0, copenhagen)
	for name, tt := range map[string]struct {
		moment ical.Moment
		// tokyo is what a clock in Tokyo shows when it comes there.
		tokyo string
	}{
		"an instant": {ical.At(at), "2026-07-01 16:30"},
		"in UTC":     {ical.At(at.UTC()), "2026-07-01 16:30"},
		"floating":   {ical.Moment{Time: at, Kind: ical.Floating}, "2026-07-01 09:30"},
		"a day":      {ical.DayOf(at), "2026-07-01 00:00"},
	} {
		sent := MomentOf(tt.moment)
		got, err := sent.Parse(copenhagen)
		if err != nil || !got.Equal(tt.moment) || got.Time.Location().String() != tt.moment.Time.Location().String() {
			t.Errorf("%s: %+v came as %v, %v; want %v", name, sent, got, err, tt.moment)
		}
		if there := sent.In(tokyo).Format("2006-01-02 15:04"); there != tt.tokyo || sent.IsZero() {
			t.Errorf("%s: in Tokyo it is %s, want %s", name, there, tt.tokyo)
		}
	}
	local := At(at.In(time.Local))
	if got, err := local.Parse(copenhagen); local.Zone != "" || err != nil || !got.Equal(ical.At(at)) || got.Time.Location() != copenhagen {
		t.Errorf("a time of this process's zone came as %v, %v", got, err)
	}
	none := MomentOf(ical.Moment{})
	if got, err := none.Parse(tokyo); !none.IsZero() || err != nil || !got.IsZero() || !none.In(tokyo).IsZero() {
		t.Errorf("no moment came as %v, %v", got, err)
	}
}

func TestAMomentOfNoKnownZoneIsRefused(t *testing.T) {
	for _, m := range []Moment{{Kind: Instant, Zone: "Mars/Base"}, {Kind: Instant, Zone: "Local"}} {
		if got, err := m.Parse(time.UTC); !errors.Is(err, ical.ErrUnknownZone) {
			t.Errorf("%+v is %v, %v; want ErrUnknownZone", m, got, err)
		}
	}
	if _, err := (Moment{Kind: "soon"}).Parse(time.UTC); err == nil {
		t.Error("a moment of an unknown kind was read")
	}
}

func TestARangeIsChecked(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for to, ok := range map[time.Time]bool{from.AddDate(1, 0, 0): true, from: false, from.Add(-1): false, from.AddDate(2, 0, 0): false} {
		if err := CheckRange(from, to); (err == nil) != ok || !ok && !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("until %v: %v", to, err)
		}
	}
}

func TestAScopeAndWhomToTellAreRead(t *testing.T) {
	for s, want := range map[Scope]ical.Scope{This: ical.This, Later: ical.ThisAndLater, All: ical.All} {
		if got, err := s.Parse(); got != want || err != nil {
			t.Errorf("%s is %v, %v", s, got, err)
		}
	}
	if _, err := Scope("some").Parse(); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("an unknown scope: %v", err)
	}
	for tell, want := range map[Tell]bool{TellGuests: true, TellNobody: false} {
		if got, err := tell.Parse(); got != want || err != nil {
			t.Errorf("%s is %v, %v", tell, got, err)
		}
	}
	if _, err := Tell("").Parse(); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("nobody in particular: %v", err)
	}
}
