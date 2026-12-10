package font

import (
	"encoding/binary"
	"testing"
)

func lysHhea(longMetrics uint16) []byte {
	h := make([]byte, 36)
	binary.BigEndian.PutUint16(h[0:], 1)
	binary.BigEndian.PutUint16(h[34:], longMetrics)
	return h
}

func TestMetricsListingMoreLongMetricsThanGlyphsReadTheGlyphs(t *testing.T) {
	hmtx := []byte{0, 100, 0, 1, 0, 200, 0, 2, 0, 50, 0, 3}
	_, table, err := loadHVtmx(lysHhea(3), hmtx, 2)
	if err != nil {
		t.Fatalf("metrics of 3 long metrics for 2 glyphs: %v", err)
	}
	if a, b := table.Advance(0), table.Advance(1); a != 100 || b != 200 || len(table.Metrics) != 2 {
		t.Errorf("advances %d and %d over %d metrics, want 100 and 200 over 2", a, b, len(table.Metrics))
	}
}

func TestMetricsListingNoLongMetricsAreRejected(t *testing.T) {
	if _, table, err := loadHVtmx(lysHhea(0), []byte{0, 1, 0, 2}, 2); err == nil {
		t.Errorf("metrics with no long metrics for 2 glyphs read as %+v", table)
	}
}
