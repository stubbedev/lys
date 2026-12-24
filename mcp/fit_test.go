package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/ctl/ops/file"
	"github.com/stubbedev/lys/lib/mediatype"
)

// noise is a picture that no format makes small.
func noise(w, h int, alpha uint8) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, w, h))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range picture.Pix {
		picture.Pix[i] = uint8(random.Uint32())
		if i%4 == 3 {
			picture.Pix[i] = alpha
		}
	}
	return picture
}

func asPNG(t *testing.T, picture image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestALargePictureIsMadeToFit(t *testing.T) {
	plain := image.NewNRGBA(image.Rect(0, 0, 5000, 100))
	for i := range plain.Pix {
		plain.Pix[i] = 0xff
	}
	for name, tc := range map[string]struct {
		picture     []byte
		kind, tells string
		most        image.Point
	}{
		"opaque":        {asPNG(t, noise(1200, 600, 0xff)), mediatype.JPEG, "1200x600", image.Pt(1199, 599)},
		"see-through":   {asPNG(t, noise(600, 300, 0x80)), mediatype.PNG, "600x300", image.Pt(599, 299)},
		"tall and thin": {asPNG(t, noise(2, 60000, 0xff)), mediatype.JPEG, "2x60000", image.Pt(1, longestSide)},
		"small as JPEG": {asPNG(t, plain), mediatype.JPEG, "5000x100", image.Pt(longestSide, 81)},
	} {
		fitting, kind, note, err := smaller(tc.picture)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(fitting) > maxResultBytes || kind != tc.kind {
			t.Errorf("%s: %d bytes of %s, want at most %d of %s", name, len(fitting), kind, maxResultBytes, tc.kind)
		}
		shown, _, err := image.DecodeConfig(bytes.NewReader(fitting))
		if held := http.DetectContentType(fitting); err != nil || held != kind {
			t.Fatalf("%s: holds %s: %v", name, held, err)
		}
		if shown.Width > tc.most.X || shown.Height > tc.most.Y || !strings.Contains(note, tc.tells+" pixels") {
			t.Errorf("%s: %dx%d, told as %q", name, shown.Width, shown.Height, note)
		}
	}
}

// TestAPictureIsTurnedAsItIsShown gives a picture whose top is red a tag that
// shows it on its side.
func TestAPictureIsTurnedAsItIsShown(t *testing.T) {
	picture := noise(1200, 600, 0xff)
	for x := range 1200 {
		for y := range 300 {
			picture.Set(x, y, color.NRGBA{R: 0xff, A: 0xff})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, picture, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	const turnedRight = 6
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	exif[29] = turnedRight
	fitting, _, note, err := smaller(append(append(bytes.Clone(encoded.Bytes()[:2]), exif...), encoded.Bytes()[2:]...))
	if err != nil {
		t.Fatal(err)
	}
	shown, err := jpeg.Decode(bytes.NewReader(fitting))
	if err != nil {
		t.Fatal(err)
	}
	size := shown.Bounds().Size()
	red, green, _, _ := shown.At(size.X*3/4, size.Y/2).RGBA()
	if size.X >= size.Y || red < 0xe000 || green > 0x2000 || !strings.Contains(note, "600x1200 pixels") {
		t.Errorf("%v with %x and %x on the right, told as %q", size, red, green, note)
	}
}

func TestAPictureThatCannotBeReadIsNotMadeSmaller(t *testing.T) {
	cut := asPNG(t, noise(600, 600, 0xff))[:300<<10]
	if _, _, _, err := smaller(cut); err == nil {
		t.Error("a cut picture was made smaller")
	}
	huge := asPNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	copy(huge[16:], "\x00\x00\x3f\xff\x00\x00\x3f\xff")
	if _, _, _, err := smaller(huge); err == nil {
		t.Error("a picture of 16383x16383 pixels was decoded")
	}
}

// TestALargeFileReachesTheClientWholeOrNotAtAll reads files as a client does.
func TestALargeFileReachesTheClientWholeOrNotAtAll(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	picture := write("a.png", asPNG(t, noise(700, 700, 0xff)))
	small := write("b.png", asPNG(t, noise(10, 10, 0xff)))
	data := write("c.bin", bytes.Repeat([]byte{0xff}, maxDataBytes+1))
	srv := NewServer(NewRegistry(NounGroups([]op.Noun{file.Noun(dial.New())}, os.Getenv), confirming(), nil, nil), func(string) Policy { return Policy{Settings: confirming()} })
	read := func(args map[string]any) (result struct {
		Content []struct {
			Type, Text, MimeType string
			Data                 []byte
		}
		IsError bool
	},
	) {
		t.Helper()
		request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "file_read", "arguments": args}})
		if err != nil {
			t.Fatal(err)
		}
		answer, err := json.Marshal(serveOne(t, srv, string(request))["result"])
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(answer, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := read(map[string]any{"location": picture}); got.IsError || len(got.Content) != 3 || !strings.Contains(got.Content[0].Text, picture) ||
		got.Content[1].MimeType != mediatype.JPEG || len(got.Content[1].Data) > maxResultBytes || !strings.Contains(got.Content[2].Text, "700x700 pixels") {
		t.Errorf("a large picture: %+v", got)
	}
	if got := read(map[string]any{"location": small}); got.IsError || len(got.Content) != 2 || got.Content[1].MimeType != mediatype.PNG {
		t.Errorf("a small picture: %+v", got)
	}
	if got := read(map[string]any{"location": picture, "length": 1000}); got.IsError || len(got.Content) != 1 || !strings.Contains(got.Content[0].Text, `"next": 1000`) {
		t.Errorf("a part of a picture: %+v", got)
	}
	if got := read(map[string]any{"location": data}); !got.IsError || !strings.Contains(got.Content[0].Text, elsewhere("file_read")) {
		t.Errorf("large data: %+v", got)
	}
	if got := read(map[string]any{"location": data, "length": maxDataBytes}); got.IsError || strings.Contains(got.Content[0].Text, truncatedMarker) {
		t.Errorf("a part of large data: error %t", got.IsError)
	}
}

// TestEveryToolThatAnswersWithDataTellsHowToGetAllOfIt goes over what the
// tools return.
func TestEveryToolThatAnswersWithDataTellsHowToGetAllOfIt(t *testing.T) {
	binary := reflect.TypeFor[interface{ Binary() []byte }]()
	for _, noun := range ops.Nouns(dial.New()) {
		for _, operation := range noun.Operations() {
			tool := toolName(operation)
			if holds := operation.Returns.Implements(binary); holds != (elsewhere(tool) != "") {
				t.Errorf("%s answers with data: %t, tells how to get all of it: %t", tool, holds, elsewhere(tool) != "")
			}
		}
	}
}

func TestTheReasonOfALongAnswerStandsAloneWithoutAnotherWay(t *testing.T) {
	if err := tooLong("capture_screen", context.Canceled); err.Error() != context.Canceled.Error() {
		t.Error(err)
	}
}
