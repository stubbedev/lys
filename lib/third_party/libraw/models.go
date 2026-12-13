package libraw

// NormalizedModel is the name LibRaw 0.22.3 gives a maker's camera of
// EXIF model model, which its colour table lists it by: the model one of
// normalize_model.cpp's aliases (so far Olympus's and Panasonic's)
// stands for, else model itself.
func NormalizedModel(maker, model string) string {
	for _, a := range aliases {
		if a.maker != maker {
			continue
		}
		if model == a.model {
			return model
		}
		for _, alias := range a.aliases {
			if model == alias {
				return a.model
			}
		}
	}
	return model
}

// aliases are normalize_model.cpp's aliases, in its order: each model
// and the EXIF models it is known by (one of Panasonic's two run
// together, "DC-ZS220D" "DC-TX2", as C joins them).
var aliases = [...]struct {
	maker, model string
	aliases      []string
}{
	{"Olympus", "AIR A01", []string{"AIR-A01"}},
	{"Olympus", "C-3030Z", []string{"C3030Z"}},
	{"Olympus", "C-5050Z", []string{"C5050Z"}},
	{"Olympus", "C-5060WZ", []string{"C5060WZ"}},
	{"Olympus", "C-7000Z", []string{"C7000Z", "C70Z,C7000Z", "C70Z"}},
	{"Olympus", "C-7070WZ", []string{"C7070WZ"}},
	{"Olympus", "C-8080WZ", []string{"C8080WZ"}},
	{"Olympus", "C-350Z", []string{"C350Z", "X200,D560Z,C350Z", "X200", "D560Z"}},
	{"Olympus", "C-740UZ", []string{"C740UZ"}},
	{"Olympus", "C-770UZ", []string{"C770UZ"}},
	{"Olympus", "E-20", []string{"E-20,E-20N,E-20P", "E-20N", "E-20P"}},
	{"Olympus", "E-M10 Mark II", []string{"E-M10MarkII", "E-M10_M2", "piX 5oo"}},
	{"Olympus", "E-M10 Mark III", []string{"E-M10MarkIII", "E-M10_M3"}},
	{"Olympus", "E-M10 Mark IV", []string{"E-M10MarkIV", "E-M10_M4"}},
	{"Olympus", "E-M1 Mark II", []string{"E-M1MarkII", "E-M1_M2"}},
	{"Olympus", "E-M1 Mark III", []string{"E-M1MarkIII", "E-M1_M3"}},
	{"Olympus", "E-M5 Mark II", []string{"E-M5MarkII", "E-M5_M2"}},
	{"Olympus", "E-M5 Mark III", []string{"E-M5MarkIII", "E-M5_M3"}},
	{"Olympus", "OM-1 Mark II", []string{"OM-1MarkII", "OM-1_M2"}},
	{"Olympus", "SH-2", []string{"SH-3"}},
	{"Olympus", "SP-310", []string{"SP310"}},
	{"Olympus", "SP-320", []string{"SP320"}},
	{"Olympus", "SP-350", []string{"SP350"}},
	{"Olympus", "SP-500UZ", []string{"SP500UZ"}},
	{"Olympus", "SP-510UZ", []string{"SP510UZ"}},
	{"Olympus", "SP-550UZ", []string{"SP550UZ"}},
	{"Olympus", "SP-560UZ", []string{"SP560UZ"}},
	{"Olympus", "SP-565UZ", []string{"SP565UZ"}},
	{"Olympus", "SP-570UZ", []string{"SP570UZ"}},
	{"Olympus", "Stylus 1", []string{"STYLUS1", "STYLUS1s", "STYLUS1,1s"}},
	{"Panasonic", "DMC-FX150", []string{"DMC-FX180"}},
	{"Panasonic", "DC-FZ1000M2", []string{"DC-FZ10002", "V-Lux 5"}},
	{"Panasonic", "DMC-FZ1000", []string{"V-LUX (Typ 114)"}},
	{"Panasonic", "DMC-FZ2500", []string{"DMC-FZ2000", "DMC-FZH1"}},
	{"Panasonic", "DMC-FZ100", []string{"V-LUX 2"}},
	{"Panasonic", "DMC-FZ150", []string{"V-LUX 3"}},
	{"Panasonic", "DMC-FZ200", []string{"V-LUX 4"}},
	{"Panasonic", "DMC-FZ300", []string{"DMC-FZ330"}},
	{"Panasonic", "DMC-FZ35", []string{"DMC-FZ38"}},
	{"Panasonic", "DMC-FZ40", []string{"DMC-FZ42", "DMC-FZ45", "DC-FZ40", "DC-FZ42", "DC-FZ45"}},
	{"Panasonic", "DMC-FZ50", []string{"V-LUX 1", "V-LUX1"}},
	{"Panasonic", "DMC-FZ70", []string{"DMC-FZ72"}},
	{"Panasonic", "DC-FZ80", []string{"DC-FZ81", "DC-FZ82", "DC-FZ83", "DC-FZ85"}},
	{"Panasonic", "DMC-LC1", []string{"DIGILUX 2", "Digilux 2", "DIGILUX2"}},
	{"Panasonic", "DMC-LF1", []string{"C (Typ 112)"}},
	{"Panasonic", "DC-LX100M2", []string{"D-Lux 7"}},
	{"Panasonic", "DMC-LX100", []string{"D-LUX (Typ 109)", "D-Lux (Typ 109)"}},
	{"Panasonic", "DMC-LX1", []string{"D-Lux2", "D-LUX2", "D-LUX 2"}},
	{"Panasonic", "DMC-LX2", []string{"D-LUX 3", "D-LUX3"}},
	{"Panasonic", "DMC-LX3", []string{"D-LUX 4"}},
	{"Panasonic", "DMC-LX5", []string{"D-LUX 5"}},
	{"Panasonic", "DMC-LX7", []string{"D-LUX 6"}},
	{"Panasonic", "DMC-LX9", []string{"DMC-LX10", "DMC-LX15"}},
	{"Panasonic", "DMC-ZS100", []string{"DMC-ZS110", "DMC-TZ100", "DMC-TZ101", "DMC-TZ110", "DMC-TX1"}},
	{"Panasonic", "DC-ZS200", []string{"DC-ZS220", "DC-TZ200", "DC-TZ202", "DC-TZ220", "DC-TZ200D", "DC-TZ202D", "DC-TZ220D", "DC-ZS200D", "DC-ZS220DDC-TX2", "C-Lux", "CAM-DC25"}},
	{"Panasonic", "DMC-ZS40", []string{"DMC-TZ60", "DMC-TZ61"}},
	{"Panasonic", "DMC-ZS50", []string{"DMC-TZ70", "DMC-TZ71"}},
	{"Panasonic", "DMC-ZS60", []string{"DMC-TZ80", "DMC-TZ81", "DMC-TZ82", "DMC-TZ85"}},
	{"Panasonic", "DC-ZS70", []string{"DC-TZ90", "DC-TZ91", "DC-TZ92", "DC-TZ93"}},
	{"Panasonic", "DC-ZS80", []string{"DC-TZ95", "DC-TZ96", "DC-TZ97"}},
	{"Panasonic", "DC-G100", []string{"DC-G110"}},
	{"Panasonic", "DC-G99", []string{"DC-G90", "DC-G91", "DC-G95"}},
	{"Panasonic", "DMC-G7", []string{"DMC-G70"}},
	{"Panasonic", "DMC-G8", []string{"DMC-G80", "DMC-G81", "DMC-G85"}},
	{"Panasonic", "DMC-GH4", []string{"AG-GH4", "CGO4"}},
	{"Panasonic", "DC-GF10", []string{"DC-GF90", "DC-GX880"}},
	{"Panasonic", "DC-GF9", []string{"DC-GX850", "DC-GX800"}},
	{"Panasonic", "DMC-GM1", []string{"DMC-GM1S"}},
	{"Panasonic", "DMC-GX85", []string{"DMC-GX80", "DMC-GX7MK2"}},
	{"Panasonic", "DC-GX9", []string{"DC-GX7MK3"}},
	{"Panasonic", "DMC-L1", []string{"DIGILUX 3", "DIGILUX3"}},
}
