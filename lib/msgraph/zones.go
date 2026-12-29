package msgraph

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// windowsZone is a time zone as Windows calls it, and one of the tz
// database whose clocks go as it does.
type windowsZone struct{ name, location string }

// windowsZones are the zones Windows has, with the location that CLDR gives
// each for the world as a whole (windowsZones.xml, under the Unicode License
// v3).
var windowsZones = [...]windowsZone{
	{"Dateline Standard Time", "Etc/GMT+12"},
	{"UTC-11", "Etc/GMT+11"},
	{"Aleutian Standard Time", "America/Adak"},
	{"Hawaiian Standard Time", "Pacific/Honolulu"},
	{"Marquesas Standard Time", "Pacific/Marquesas"},
	{"Alaskan Standard Time", "America/Anchorage"},
	{"UTC-09", "Etc/GMT+9"},
	{"Pacific Standard Time (Mexico)", "America/Tijuana"},
	{"UTC-08", "Etc/GMT+8"},
	{"Pacific Standard Time", "America/Los_Angeles"},
	{"US Mountain Standard Time", "America/Phoenix"},
	{"Mountain Standard Time (Mexico)", "America/Mazatlan"},
	{"Mountain Standard Time", "America/Denver"},
	{"British Columbia Standard Time", "America/Vancouver"},
	{"Yukon Standard Time", "America/Whitehorse"},
	{"Alberta Standard Time", "America/Edmonton"},
	{"Central America Standard Time", "America/Guatemala"},
	{"Central Standard Time", "America/Chicago"},
	{"Easter Island Standard Time", "Pacific/Easter"},
	{"Central Standard Time (Mexico)", "America/Mexico_City"},
	{"Canada Central Standard Time", "America/Regina"},
	{"Manitoba Standard Time", "America/Winnipeg"},
	{"SA Pacific Standard Time", "America/Bogota"},
	{"Eastern Standard Time (Mexico)", "America/Cancun"},
	{"Eastern Standard Time", "America/New_York"},
	{"Haiti Standard Time", "America/Port-au-Prince"},
	{"Cuba Standard Time", "America/Havana"},
	{"US Eastern Standard Time", "America/Indianapolis"},
	{"Turks And Caicos Standard Time", "America/Grand_Turk"},
	{"Paraguay Standard Time", "America/Asuncion"},
	{"Atlantic Standard Time", "America/Halifax"},
	{"Venezuela Standard Time", "America/Caracas"},
	{"Central Brazilian Standard Time", "America/Cuiaba"},
	{"SA Western Standard Time", "America/La_Paz"},
	{"Pacific SA Standard Time", "America/Santiago"},
	{"Newfoundland Standard Time", "America/St_Johns"},
	{"Tocantins Standard Time", "America/Araguaina"},
	{"E. South America Standard Time", "America/Sao_Paulo"},
	{"SA Eastern Standard Time", "America/Cayenne"},
	{"Argentina Standard Time", "America/Buenos_Aires"},
	{"Greenland Standard Time", "America/Godthab"},
	{"Montevideo Standard Time", "America/Montevideo"},
	{"Magallanes Standard Time", "America/Punta_Arenas"},
	{"Saint Pierre Standard Time", "America/Miquelon"},
	{"Bahia Standard Time", "America/Bahia"},
	{"UTC-02", "Etc/GMT+2"},
	{"Azores Standard Time", "Atlantic/Azores"},
	{"Cape Verde Standard Time", "Atlantic/Cape_Verde"},
	{"UTC", "Etc/UTC"},
	{"GMT Standard Time", "Europe/London"},
	{"Greenwich Standard Time", "Atlantic/Reykjavik"},
	{"Sao Tome Standard Time", "Africa/Sao_Tome"},
	{"Morocco Standard Time", "Africa/Casablanca"},
	{"W. Europe Standard Time", "Europe/Berlin"},
	{"Central Europe Standard Time", "Europe/Budapest"},
	{"Romance Standard Time", "Europe/Paris"},
	{"Central European Standard Time", "Europe/Warsaw"},
	{"W. Central Africa Standard Time", "Africa/Lagos"},
	{"Jordan Standard Time", "Asia/Amman"},
	{"GTB Standard Time", "Europe/Bucharest"},
	{"Middle East Standard Time", "Asia/Beirut"},
	{"Egypt Standard Time", "Africa/Cairo"},
	{"E. Europe Standard Time", "Europe/Chisinau"},
	{"Syria Standard Time", "Asia/Damascus"},
	{"West Bank Standard Time", "Asia/Hebron"},
	{"South Africa Standard Time", "Africa/Johannesburg"},
	{"FLE Standard Time", "Europe/Kiev"},
	{"Israel Standard Time", "Asia/Jerusalem"},
	{"South Sudan Standard Time", "Africa/Juba"},
	{"Kaliningrad Standard Time", "Europe/Kaliningrad"},
	{"Sudan Standard Time", "Africa/Khartoum"},
	{"Libya Standard Time", "Africa/Tripoli"},
	{"Namibia Standard Time", "Africa/Windhoek"},
	{"Arabic Standard Time", "Asia/Baghdad"},
	{"Turkey Standard Time", "Europe/Istanbul"},
	{"Arab Standard Time", "Asia/Riyadh"},
	{"Belarus Standard Time", "Europe/Minsk"},
	{"Russian Standard Time", "Europe/Moscow"},
	{"E. Africa Standard Time", "Africa/Nairobi"},
	{"Iran Standard Time", "Asia/Tehran"},
	{"Arabian Standard Time", "Asia/Dubai"},
	{"Astrakhan Standard Time", "Europe/Astrakhan"},
	{"Azerbaijan Standard Time", "Asia/Baku"},
	{"Russia Time Zone 3", "Europe/Samara"},
	{"Mauritius Standard Time", "Indian/Mauritius"},
	{"Saratov Standard Time", "Europe/Saratov"},
	{"Georgian Standard Time", "Asia/Tbilisi"},
	{"Volgograd Standard Time", "Europe/Volgograd"},
	{"Caucasus Standard Time", "Asia/Yerevan"},
	{"Afghanistan Standard Time", "Asia/Kabul"},
	{"West Asia Standard Time", "Asia/Tashkent"},
	{"Ekaterinburg Standard Time", "Asia/Yekaterinburg"},
	{"Pakistan Standard Time", "Asia/Karachi"},
	{"Qyzylorda Standard Time", "Asia/Qyzylorda"},
	{"India Standard Time", "Asia/Calcutta"},
	{"Sri Lanka Standard Time", "Asia/Colombo"},
	{"Nepal Standard Time", "Asia/Katmandu"},
	{"Central Asia Standard Time", "Asia/Bishkek"},
	{"Bangladesh Standard Time", "Asia/Dhaka"},
	{"Omsk Standard Time", "Asia/Omsk"},
	{"Myanmar Standard Time", "Asia/Rangoon"},
	{"SE Asia Standard Time", "Asia/Bangkok"},
	{"Altai Standard Time", "Asia/Barnaul"},
	{"W. Mongolia Standard Time", "Asia/Hovd"},
	{"North Asia Standard Time", "Asia/Krasnoyarsk"},
	{"N. Central Asia Standard Time", "Asia/Novosibirsk"},
	{"Tomsk Standard Time", "Asia/Tomsk"},
	{"China Standard Time", "Asia/Shanghai"},
	{"North Asia East Standard Time", "Asia/Irkutsk"},
	{"Singapore Standard Time", "Asia/Singapore"},
	{"W. Australia Standard Time", "Australia/Perth"},
	{"Taipei Standard Time", "Asia/Taipei"},
	{"Ulaanbaatar Standard Time", "Asia/Ulaanbaatar"},
	{"Aus Central W. Standard Time", "Australia/Eucla"},
	{"Transbaikal Standard Time", "Asia/Chita"},
	{"Tokyo Standard Time", "Asia/Tokyo"},
	{"North Korea Standard Time", "Asia/Pyongyang"},
	{"Korea Standard Time", "Asia/Seoul"},
	{"Yakutsk Standard Time", "Asia/Yakutsk"},
	{"Cen. Australia Standard Time", "Australia/Adelaide"},
	{"AUS Central Standard Time", "Australia/Darwin"},
	{"E. Australia Standard Time", "Australia/Brisbane"},
	{"AUS Eastern Standard Time", "Australia/Sydney"},
	{"West Pacific Standard Time", "Pacific/Port_Moresby"},
	{"Tasmania Standard Time", "Australia/Hobart"},
	{"Vladivostok Standard Time", "Asia/Vladivostok"},
	{"Lord Howe Standard Time", "Australia/Lord_Howe"},
	{"Bougainville Standard Time", "Pacific/Bougainville"},
	{"Russia Time Zone 10", "Asia/Srednekolymsk"},
	{"Magadan Standard Time", "Asia/Magadan"},
	{"Norfolk Standard Time", "Pacific/Norfolk"},
	{"Sakhalin Standard Time", "Asia/Sakhalin"},
	{"Central Pacific Standard Time", "Pacific/Guadalcanal"},
	{"Russia Time Zone 11", "Asia/Kamchatka"},
	{"New Zealand Standard Time", "Pacific/Auckland"},
	{"UTC+12", "Etc/GMT-12"},
	{"Fiji Standard Time", "Pacific/Fiji"},
	{"Chatham Islands Standard Time", "Pacific/Chatham"},
	{"UTC+13", "Etc/GMT-13"},
	{"Tonga Standard Time", "Pacific/Tongatapu"},
	{"Samoa Standard Time", "Pacific/Apia"},
	{"Line Islands Standard Time", "Pacific/Kiritimati"},
}

// zoneUTC is what Microsoft calls UTC.
const zoneUTC = "UTC"

// dateTime is a time as Microsoft Graph has it: what the clock shows, and in
// which zone.
type dateTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

// clockLayout is what a dateTime's clock shows. It reads fractions of a
// second as well.
const clockLayout = "2006-01-02T15:04:05"

// zones turns times into Microsoft's and back.
type zones struct {
	// reader is where a floating time is, and one of a zone nobody knows.
	reader *time.Location

	mu     sync.Mutex
	called map[string]windowsZone
}

func newZones(reader *time.Location) *zones {
	return &zones{reader: reader, called: map[string]windowsZone{}}
}

// The years in which two zones have to go alike to be taken for one.
const (
	alikeFrom  = 2020
	alikeUntil = 2030
)

// alike reports zones whose clocks show the same.
func alike(a, b *time.Location) bool {
	at, until := time.Date(alikeFrom, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(alikeUntil, 1, 1, 0, 0, 0, 0, time.UTC)
	for at.Before(until) {
		_, x := at.In(a).Zone()
		_, y := at.In(b).Zone()
		_, next := at.In(a).ZoneBounds()
		_, other := at.In(b).ZoneBounds()
		if x != y || !next.Equal(other) {
			return false
		}
		if next.IsZero() {
			return true
		}
		at = next
	}
	return true
}

// windows is the zone of Windows that goes as loc does, the zero one for
// none.
func (z *zones) windows(loc *time.Location) (windowsZone, error) {
	if loc == time.UTC {
		return windowsZone{zoneUTC, zoneUTC}, nil
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if found, ok := z.called[loc.String()]; ok {
		return found, nil
	}
	found := windowsZone{}
	if i := slices.IndexFunc(windowsZones[:], func(w windowsZone) bool { return w.location == loc.String() }); i >= 0 {
		found = windowsZones[i]
	}
	for _, w := range windowsZones {
		if found.name != "" {
			break
		}
		other, err := time.LoadLocation(w.location)
		if err != nil {
			return windowsZone{}, fmt.Errorf("the time zone %s: %w", w.name, err)
		}
		if alike(loc, other) {
			found = w
		}
	}
	z.called[loc.String()] = found
	return found, nil
}

// location is the zone that Microsoft calls name, nil for one that nobody
// knows. It is that of was, where that goes by the same name.
func (z *zones) location(name string, was ical.Moment) (*time.Location, error) {
	if was.Kind == ical.Instant && !was.IsZero() {
		called, err := z.windows(was.Time.Location())
		if err != nil {
			return nil, err
		}
		if called.name == name {
			return was.Time.Location(), nil
		}
	}
	if name == zoneUTC {
		return time.UTC, nil
	}
	if i := slices.IndexFunc(windowsZones[:], func(w windowsZone) bool { return w.name == name }); i >= 0 {
		name = windowsZones[i].location
	}
	if name == "" || name == time.Local.String() {
		return nil, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, nil //nolint:nilerr // a zone that nobody knows is no failure
	}
	return loc, nil
}

// clock is m as Microsoft has it: a day at its midnight, and a time in a
// zone that Windows has none for, in UTC.
func (z *zones) clock(m ical.Moment) (dateTime, error) {
	if m.Kind == ical.Day {
		return dateTime{m.Time.Format(clockLayout), zoneUTC}, nil
	}
	t := m.Time
	if m.Kind == ical.Floating {
		t = m.In(z.reader)
	}
	zone, err := z.windows(t.Location())
	if err != nil {
		return dateTime{}, err
	}
	if zone.name == "" {
		zone = windowsZone{zoneUTC, zoneUTC}
	}
	loc, err := time.LoadLocation(zone.location)
	if err != nil {
		return dateTime{}, fmt.Errorf("the time zone %s: %w", zone.name, err)
	}
	return dateTime{t.In(loc).Format(clockLayout), zone.name}, nil
}

// instant is the time d tells.
func (z *zones) instant(d dateTime) (time.Time, error) {
	loc, err := z.location(d.TimeZone, ical.Moment{})
	if err != nil {
		return time.Time{}, err
	}
	if loc == nil {
		loc = z.reader
	}
	t, err := time.ParseInLocation(clockLayout, d.DateTime, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("read a time: %w", err)
	}
	return t, nil
}

// moment is the time d tells, kept in the zone Microsoft calls zone, or in
// that of was where it goes by that name.
func (z *zones) moment(d dateTime, zone string, was ical.Moment) (ical.Moment, error) {
	t, err := z.instant(d)
	if err != nil {
		return ical.Moment{}, err
	}
	loc, err := z.location(zone, was)
	if err != nil {
		return ical.Moment{}, err
	}
	if loc == nil {
		loc = z.reader
	}
	return ical.At(t.In(loc)), nil
}

// day is the day d is on: that of its own clock where it shows midnight, as
// it does for an event, and else, as for a task whose list keeps midnight
// elsewhere, that of the reader's.
func (z *zones) day(d dateTime) (ical.Moment, error) {
	t, err := z.instant(d)
	if err != nil {
		return ical.Moment{}, err
	}
	if h, m, s := t.Clock(); h != 0 || m != 0 || s != 0 {
		t = t.In(z.reader)
	}
	return ical.DayOf(t), nil
}
