package libraw

// NormalizedModel is the name LibRaw 0.22.3 gives a maker's camera of
// EXIF model model, which its colour table lists it by: the model one of
// normalize_model.cpp's aliases (so far Olympus's) stands for, else
// model itself.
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
// and the EXIF models it is known by.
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
}
