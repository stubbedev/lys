package fontfiles

import "testing"

func TestTheUIFamilyIsHandedOutByName(t *testing.T) {
	files, err := (Installed{}).Family("Geist")
	if err != nil || len(files) != 1 || len(files[0]) == 0 {
		t.Fatalf("Geist gave %d files (%v), want its embedded file", len(files), err)
	}
}

func TestANonGenericIsRefused(t *testing.T) {
	if family, err := (Installed{}).Generic("Geist"); err == nil {
		t.Fatalf("a family name resolved as a generic to %q", family)
	}
}
