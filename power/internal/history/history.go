// Package history keeps the log of when the charger came out, which is the
// training data for the unplug-time prediction.
package history

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/power/internal/statefile"
)

// MinutesPerDay bounds Entry.Minute.
const MinutesPerDay = 24 * 60

// Entry is one recorded unplug: ISO weekday (1 = Monday .. 7 = Sunday),
// minute of the local day, and whether the laptop left a dock.
type Entry struct {
	Dow    int
	Minute int
	Docked bool
}

// dockedMark ends the line of an unplug from a dock. Lines without it,
// among them every line written before docks were told apart, are
// unplugs from a bare charger or an unknown one.
const dockedMark = "docked"

// At places t on the local weekly clock the history is recorded in.
func At(t time.Time) Entry {
	return Entry{
		Dow:    (int(t.Weekday())+6)%7 + 1,
		Minute: t.Hour()*60 + t.Minute(),
	}
}

// Load reads the unplug log. A missing file is an empty history, not an
// error; a malformed line is one, naming the line, since Add writes the
// whole log atomically and never leaves one.
func Load(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	var entries []Entry
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		entry, err := parse(scanner.Text())
		if err != nil {
			return nil, fmt.Errorf("reading %s: line %d: %w", path, line, err)
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return entries, nil
}

// Add records one unplug and trims the log to the newest keep entries.
func Add(path string, entry Entry, keep int) error {
	entries, err := Load(path)
	if err != nil {
		return err
	}
	entries = append(entries, entry)
	if len(entries) > keep {
		entries = entries[len(entries)-keep:]
	}
	buf := make([]byte, 0, len(entries)*len("7 1439 "+dockedMark+"\n"))
	for _, e := range entries {
		buf = strconv.AppendInt(buf, int64(e.Dow), 10)
		buf = append(buf, ' ')
		buf = strconv.AppendInt(buf, int64(e.Minute), 10)
		if e.Docked {
			buf = append(buf, " "+dockedMark...)
		}
		buf = append(buf, '\n')
	}
	return statefile.Write(path, buf)
}

func parse(line string) (Entry, error) {
	fields := strings.Fields(line)
	docked := len(fields) == 3 && fields[2] == dockedMark
	if len(fields) != 2 && !docked {
		return Entry{}, fmt.Errorf("%q is not a weekday, a minute and an optional %q", line, dockedMark)
	}
	d, err := strconv.Atoi(fields[0])
	if err != nil || d < 1 || d > 7 {
		return Entry{}, fmt.Errorf("weekday %q is not 1 to 7", fields[0])
	}
	m, err := strconv.Atoi(fields[1])
	if err != nil || m < 0 || m >= MinutesPerDay {
		return Entry{}, fmt.Errorf("minute %q is not 0 to %d", fields[1], MinutesPerDay-1)
	}
	return Entry{Dow: d, Minute: m, Docked: docked}, nil
}
