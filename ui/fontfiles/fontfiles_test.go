package fontfiles

import "testing"

func TestTheUIFamilyIsHandedOutByName(t *testing.T) {
	faces, err := (Installed{}).Family("Geist")
	if err != nil || len(faces) != 1 {
		t.Fatalf("Geist has %d faces (%v), want its embedded one", len(faces), err)
	}
	if data, err := faces[0].Data(); err != nil || len(data) == 0 {
		t.Fatalf("its file is %d bytes (%v)", len(data), err)
	}
}

func TestANonGenericIsRefused(t *testing.T) {
	if family, err := (Installed{}).Generic("Geist"); err == nil {
		t.Fatalf("a family name resolved as a generic to %q", family)
	}
}
