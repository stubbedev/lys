package icons

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/render"
)

// This file rewrites icons written in an older format
// (Grappa stroke attributes, or an older format version) in place, then
// drops a sentinel so later runs skip the scan. GTK's stateful icons are
// never lys's conversions and are left alone.

const (
	sentinelFilename   = ".format-version"
	legacyStrokeMarker = "gpa:stroke="
	versionAttrPrefix  = "gpa:version='"
	formatMarkerPrefix = "<?lys-format "
	// gtkStampedVersion is the last format that stamped lys's version
	// into gpa:version; its icons are current but for the stamp.
	gtkStampedVersion = 3
	writeProbePrefix  = ".write-probe."
)

// MigrationReport counts one pass.
type MigrationReport struct {
	Migrated, Skipped, Failed int
}

// Migrate rewrites every stale SVG in dir. It is a no-op when dir is
// missing or unwritable or the sentinel is current; per-file failures
// are logged, counted, and keep the sentinel from being written.
func Migrate(dir string) MigrationReport {
	if !shouldMigrate(dir) {
		return MigrationReport{}
	}
	sweepOrphanTempfiles(dir)
	report := scanAndMigrate(dir)
	if d, err := os.Open(dir); err == nil { //nolint:gosec // the icons directory
		_ = d.Sync()
		_ = d.Close()
	}
	if report.Failed == 0 {
		if err := atomicfile.WriteFile(filepath.Join(dir, sentinelFilename), fmt.Appendf(nil, "%d\n", FormatVersion), filePerm); err != nil {
			log.Printf("icons: cannot write migration sentinel; will retry next launch: %v", err)
		}
	}
	return report
}

func shouldMigrate(dir string) bool {
	return exists(dir) && !upToDate(dir) && isWritable(dir)
}

func upToDate(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, sentinelFilename)) //nolint:gosec // inside the icons directory
	if err != nil {
		return false
	}
	v, err := parseU32(strings.TrimSpace(string(data)))
	return err == nil && v >= FormatVersion
}

func isWritable(dir string) bool {
	f, err := os.CreateTemp(dir, writeProbePrefix+"*")
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	return true
}

func sweepOrphanTempfiles(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !isOrphan(dir, name) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			log.Printf("icons: cannot remove orphan tempfile %s: %v", name, err)
		}
	}
}

// isOrphan reports whether name in dir is a write probe, or the
// temporary of an atomic write a crash left behind.
func isOrphan(dir, name string) bool {
	if strings.HasPrefix(name, writeProbePrefix) {
		return true
	}
	hidden, ok := strings.CutPrefix(name, ".")
	if !ok {
		return false
	}
	end := strings.LastIndex(hidden, ".tmp")
	return end > 0 && atomicfile.IsTemporary(filepath.Join(dir, hidden[:end]), filepath.Join(dir, name))
}

func scanAndMigrate(dir string) MigrationReport {
	var report MigrationReport
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Printf("icons: cannot read icons directory: %v", err)
		report.Failed = 1
		return report
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".svg" || e.Name() == ".svg" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		content, err := readUTF8(path)
		if err != nil {
			log.Printf("icons: cannot read %s; skipping: %v", path, err)
			report.Failed++
			continue
		}
		if !needsMigration(content) {
			report.Skipped++
			continue
		}
		transformed, ok := migrated(content)
		if !ok {
			log.Printf("icons: %s produced no extractable paths; original kept untouched", path)
			report.Failed++
			continue
		}
		if err := atomicfile.WriteFile(path, []byte(transformed), filePerm); err != nil {
			log.Printf("icons: cannot write migrated icon %s: %v", path, err)
			report.Failed++
			continue
		}
		report.Migrated++
	}
	return report
}

func needsMigration(content string) bool {
	if render.IsStatefulSVG([]byte(content)) {
		return false
	}
	if strings.Contains(content, legacyStrokeMarker) {
		return true
	}
	v, ok := fileFormatVersion(content)
	return !ok || v < FormatVersion
}

func migrated(content string) (string, bool) {
	if v, ok := fileFormatVersion(content); ok && v == gtkStampedVersion && !strings.Contains(content, legacyStrokeMarker) {
		stamp := versionAttrPrefix + strconv.Itoa(gtkStampedVersion) + "'"
		if strings.Contains(content, stamp) {
			return formatMarker() + strings.Replace(content, stamp, gtkVersionAttr, 1), true
		}
	}
	return ToSymbolic(content)
}

func fileFormatVersion(content string) (uint64, bool) {
	if v, ok := delimitedVersion(content, formatMarkerPrefix, "?>"); ok {
		return v, true
	}
	return delimitedVersion(content, versionAttrPrefix, "'")
}

func delimitedVersion(content, prefix, end string) (uint64, bool) {
	_, after, ok := strings.Cut(content, prefix)
	if !ok {
		return 0, false
	}
	digits, _, ok := strings.Cut(after, end)
	if !ok {
		return 0, false
	}
	v, err := parseU32(strings.TrimSpace(digits))
	return v, err == nil
}

// parseU32 parses decimal digits with an optional '+' as a uint32.
func parseU32(s string) (uint64, error) {
	return strconv.ParseUint(strings.TrimPrefix(s, "+"), 10, 32)
}
