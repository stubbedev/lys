package body

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
)

var everyByte = func() []byte {
	b := make([]byte, 256)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}()

func requestFrame(t *testing.T, req Request) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteRequest(bufio.NewWriter(&buf), req); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func responseFrame(t *testing.T, resp Response) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteResponse(bufio.NewWriter(&buf), resp); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func frameOf(header, rest string) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(header))), header...), rest...)
}

func TestARequestCrossesAsItWasSentWithItsPiecesJoined(t *testing.T) {
	large := bytes.Repeat(everyByte, 64)
	sent := Request{
		Kind: KindDisplay, Part: "1.2",
		Messages:  []Message{{large, []byte("\r\n"), everyByte}, {}, {nil, []byte("x")}},
		Resources: []Resource{{URL: "https://example.org/a?b=<&>", Type: mediatype.PNG, Data: large}, {URL: "https://example.org/b", Type: mediatype.GIF, Data: []byte{}}},
	}
	in := bufio.NewReader(bytes.NewReader(append(requestFrame(t, sent), requestFrame(t, Request{Kind: KindBody})...)))
	want := sent
	want.Messages = []Message{{append(append(bytes.Clone(large), "\r\n"...), everyByte...)}, {{}}, {[]byte("x")}}
	got, err := ReadRequest(in)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read %+v (%v), want %+v", got, err, want)
	}
	if got, err := ReadRequest(in); err != nil || got.Kind != KindBody || len(got.Messages) != 0 {
		t.Fatalf("the request after it: %+v %v", got, err)
	}
	if _, err := ReadRequest(in); !errors.Is(err, io.EOF) {
		t.Fatalf("the end of the requests: %v", err)
	}
}

func TestAResponseCrossesAsItWasSent(t *testing.T) {
	for _, sent := range []Response{
		{Body: &Body{Text: "a <b> & c\x00", HTML: "<p>é</p>", Attachments: []Attachment{{Part: "2", Type: "x/y", Size: 3}}}},
		{Excerpts: []string{"", "café", strings.Repeat("long ", 4000), "x"}},
		{Display: &Display{Message: bytes.Repeat(everyByte, 40), Remote: []string{"https://example.org/?a&b"}, Attachments: []Attachment{}, Skipped: []string{"X"}}},
		{Part: everyByte},
	} {
		in := bufio.NewReader(bytes.NewReader(responseFrame(t, sent)))
		got, err := ReadResponse(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(sent.Part) == 0 {
			sent.Part = []byte{}
		}
		if len(sent.Excerpts) == 0 {
			sent.Excerpts = []string{}
		}
		if !reflect.DeepEqual(got, sent) || in.Buffered() != 0 {
			t.Errorf("read %+v with %d bytes left, want %+v", got, in.Buffered(), sent)
		}
	}
}

func TestAFrameCutAnywhereIsMalformed(t *testing.T) {
	request := requestFrame(t, Request{Kind: KindDisplay, Messages: []Message{{[]byte("message")}}, Resources: []Resource{{URL: "u", Type: "t", Data: []byte("data")}}})
	response := responseFrame(t, Response{Excerpts: []string{"one", "two"}, Display: &Display{Message: []byte("shown")}, Part: []byte("part")})
	for name, c := range map[string]struct {
		frame []byte
		read  func(*bufio.Reader) error
	}{
		"request":  {request, func(r *bufio.Reader) error { _, err := ReadRequest(r); return err }},
		"response": {response, func(r *bufio.Reader) error { _, err := ReadResponse(r); return err }},
	} {
		for n := range c.frame {
			err := c.read(bufio.NewReader(bytes.NewReader(c.frame[:n])))
			if n == 0 {
				if !errors.Is(err, io.EOF) || errors.Is(err, ErrFrame) {
					t.Errorf("no %s: %v, want the end", name, err)
				}
				continue
			}
			if !errors.Is(err, ErrFrame) || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("%d of the %d bytes of a %s: %v", n, len(c.frame), name, err)
			}
		}
		if err := c.read(bufio.NewReader(bytes.NewReader(c.frame))); err != nil {
			t.Errorf("the whole %s: %v", name, err)
		}
	}
}

func TestAMalformedFrameIsRefusedBeforeItsBytesAreRead(t *testing.T) {
	tooMany := strconv.Itoa(maxRequest + 1)
	for name, c := range map[string]struct {
		frame []byte
		want  error
	}{
		"no JSON":                  {frameOf("{", ""), ErrFrame},
		"another type":             {frameOf(`{"kind":7}`, ""), ErrFrame},
		"a negative size":          {frameOf(`{"kind":"body","messages":[-1]}`, ""), ErrFrame},
		"a size that is no number": {frameOf(`{"kind":"body","messages":["AAAA"]}`, ""), ErrFrame},
		"a size past 64 bits":      {frameOf(`{"kind":"body","messages":[99999999999999999999]}`, ""), ErrFrame},
		"a message past the most":  {frameOf(`{"kind":"body","messages":[`+tooMany+`]}`, ""), ErrTooLarge},
		"sizes past it together":   {frameOf(`{"kind":"body","messages":[0,1,`+strconv.Itoa(maxRequest)+`]}`, "x"), ErrTooLarge},
		"a resource past the most": {frameOf(`{"kind":"display","messages":[],"resources":[{"size":`+tooMany+`}]}`, ""), ErrTooLarge},
		"a negative resource":      {frameOf(`{"kind":"display","messages":[],"resources":[{"size":-9223372036854775808}]}`, ""), ErrFrame},
		"a header past the most":   {binary.BigEndian.AppendUint32(nil, maxRequestHeader+1), ErrTooLarge},
	} {
		if _, err := ReadRequest(bufio.NewReader(bytes.NewReader(c.frame))); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		var out bytes.Buffer
		if err := Serve(bytes.NewReader(c.frame), &out); !errors.Is(err, c.want) || out.Len() != 0 || !errors.Is(exitError(ExitCode(err)), c.want) {
			t.Errorf("%s: served with %v and %d bytes", name, err, out.Len())
		}
	}
	for name, c := range map[string]struct {
		frame []byte
		want  error
	}{
		"no JSON":                     {frameOf("null,", ""), ErrFrame},
		"a negative excerpt":          {frameOf(`{"excerpts":[3,-1]}`, "abc"), ErrFrame},
		"an excerpt that is no UTF-8": {frameOf(`{"excerpts":[2,1]}`, "a\xffb"), ErrFrame},
		"a rune cut by two excerpts":  {frameOf(`{"excerpts":[1,1]}`, "é"), ErrFrame},
		"an excerpt past the most":    {frameOf(`{"excerpts":[`+strconv.Itoa(maxResponse+1)+`]}`, ""), ErrTooLarge},
		"a part past the most":        {frameOf(`{"part":`+strconv.Itoa(maxResponse+1)+`}`, ""), ErrTooLarge},
		"a negative message to show":  {frameOf(`{"display":{"size":-1}}`, ""), ErrFrame},
		"a header past the most":      {binary.BigEndian.AppendUint32(nil, maxResponseHeader+1), ErrTooLarge},
	} {
		if _, err := ReadResponse(bufio.NewReader(bytes.NewReader(c.frame))); !errors.Is(err, c.want) {
			t.Errorf("an answer with %s: %v, want %v", name, err, c.want)
		}
	}
}

func TestTheHelperExitsAsMalformedOnAMalformedFrame(t *testing.T) {
	cmd := exec.Command(helperPath, "-memory", strconv.Itoa(DefaultMemory))
	cmd.Stdin = bytes.NewReader(frameOf(`{"kind":"body","messages":[10]}`, "short"))
	out, err := cmd.Output()
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || !errors.Is(exitError(exit.ExitCode()), ErrFrame) || len(out) != 0 || !strings.Contains(string(exit.Stderr), ErrFrame.Error()) {
		t.Fatalf("a frame cut short: %v, answered %q", err, out)
	}
}

func textMessage(size int) []byte {
	return append([]byte("Subject: x\r\nContent-Type: text/plain\r\n\r\n"), bytes.Repeat([]byte("lorem ipsum dolor sit amet consectetur adipiscing\r\n"), size/51)...)
}

func attachedMessage(size int) []byte {
	b := []byte("Subject: x\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nhello\r\n" +
		"--b\r\nContent-Type: application/octet-stream; name=a.bin\r\nContent-Disposition: attachment; filename=a.bin\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b = append(b, bytes.Repeat([]byte("QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAxMjM0\r\n"), size/78)...)
	return append(b, "--b--\r\n"...)
}

func TestTheDaemonAllocatesLittleMoreThanTheAnswersItReturns(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	p, ctx := parser(t, DefaultMemory), context.Background()
	raws := make([]Message, 100)
	for i := range raws {
		raws[i] = Message{textMessage(MaxExcerptInput - 100)}
	}
	message := attachedMessage(10 << 20)
	for name, ask := range map[string]func() (int, error){
		"excerpts of 100 messages of 64 KiB": func() (int, error) {
			got, err := p.Excerpts(ctx, raws)
			size := 0
			for _, e := range got {
				size += len(e)
			}
			return size, err
		},
		"a part of a 10 MiB message": func() (int, error) {
			got, err := p.Part(ctx, message, "2")
			return len(got), err
		},
	} {
		var returned int
		var err error
		answer := func() {
			if returned, err = ask(); err != nil {
				t.Fatal(err)
			}
		}
		got := testbuild.AllocatedAfter(answer, answer)
		t.Logf("%s: %d B in %d allocations for %d B returned", name, got.Bytes, got.Mallocs, returned)
		if budget := uint64(returned) / 10 * 11; returned < 1<<19 || got.Bytes > budget {
			t.Errorf("%s: %d B allocated for %d B returned, budget %d", name, got.Bytes, returned, budget)
		}
	}
}
