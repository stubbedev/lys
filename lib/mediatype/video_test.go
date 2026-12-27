package mediatype

import "testing"

func TestIsVideo(t *testing.T) {
	for name, want := range map[string]bool{MP4: true, MPEGTS: true, ASF: true, Ogg: false, PNG: false, Bytes: false, "": false} {
		if got := IsVideo(name); got != want {
			t.Errorf("IsVideo(%q) = %v, want %v", name, got, want)
		}
	}
}
