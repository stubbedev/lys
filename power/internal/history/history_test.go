package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAt(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CEST", 2*60*60)
	tests := []struct {
		at   time.Time
		want Entry
	}{
		{time.Date(2026, 1, 5, 16, 0, 0, 0, loc), Entry{Dow: 1, Minute: 960}},
		{time.Date(2026, 1, 11, 23, 59, 59, 0, loc), Entry{Dow: 7, Minute: 1439}},
		{time.Date(2026, 1, 7, 0, 0, 0, 0, loc), Entry{Dow: 3, Minute: 0}},
	}
	for _, tt := range tests {
		if got := At(tt.at); got != tt.want {
			t.Errorf("At(%v) = %+v, want %+v", tt.at, got, tt.want)
		}
	}
}

func TestLoadMissingFileIsEmpty(t *testing.T) {
	t.Parallel()
	entries, err := Load(filepath.Join(t.TempDir(), "unplugs"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("Load() = %v, want empty", entries)
	}
}

func TestAddAppendsAndTrims(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "state", "unplugs")

	if err := Add(path, Entry{Dow: 1, Minute: 600}, 3); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if err := Add(path, Entry{Dow: 2, Minute: 700}, 3); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if err := Add(path, Entry{Dow: 3, Minute: 800}, 3); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if err := Add(path, Entry{Dow: 4, Minute: 900}, 3); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	entries, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []Entry{{Dow: 2, Minute: 700}, {Dow: 3, Minute: 800}, {Dow: 4, Minute: 900}}
	if len(entries) != len(want) {
		t.Fatalf("Load() = %v, want %v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entries[%d] = %v, want %v", i, entries[i], want[i])
		}
	}
}

func TestLoadRefusesAMalformedLineNamingIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ line, want string }{
		{"not a record", `line 2: "not a record" is not a weekday`},
		{"9 700", `line 2: weekday "9" is not 1 to 7`},
		{"x 700", `line 2: weekday "x" is not 1 to 7`},
		{"2 -5", `line 2: minute "-5" is not 0 to 1439`},
		{"3 2500", `line 2: minute "2500" is not 0 to 1439`},
		{"3 620 undocked", `line 2: "3 620 undocked" is not a weekday`},
		{"4 630 docked extra", `line 2: "4 630 docked extra" is not a weekday`},
	} {
		path := filepath.Join(t.TempDir(), "unplugs")
		if err := os.WriteFile(path, []byte("1 600\n"+tc.line+"\n4 1030\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		entries, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Load with %q = %v, %v; want an error naming %s and %s", tc.line, entries, err, path, tc.want)
		}
		if err := Add(path, Entry{Dow: 5, Minute: 640}, 10); err == nil {
			t.Errorf("Add over %q succeeded, rewriting the log without it", tc.line)
		}
	}
}

func TestDockedUnplugsRoundTripBesideOlderLines(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "unplugs")
	if err := os.WriteFile(path, []byte("1 600\n2 610 docked\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Add(path, Entry{Dow: 5, Minute: 640, Docked: true}, 10); err != nil {
		t.Fatal(err)
	}
	entries, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{Dow: 1, Minute: 600}, {Dow: 2, Minute: 610, Docked: true}, {Dow: 5, Minute: 640, Docked: true}}
	if len(entries) != len(want) {
		t.Fatalf("Load() = %v, want %v", entries, want)
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entries[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}
}
