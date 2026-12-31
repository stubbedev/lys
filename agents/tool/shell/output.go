package shell

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// keptTail is how much of the end of an output is held in memory, and
	// keptHead of its beginning.
	keptTail = 64 << 10
	keptHead = 6_000
	// maxLog is how much of an output its file holds.
	maxLog = 64 << 20
	// maxText is how much of an output the model reads at once.
	maxText = 30_000
)

// output is what a command writes: the beginning and the end in memory, all
// of it in a file once it is more than that.
type output struct {
	path string
	live func(string)

	mu    sync.Mutex
	head  []byte
	tail  []byte
	total int64
	log   *os.File
	err   error
	// held is the end of what was written last, where it may go on.
	held []byte
}

// Write implements io.Writer. It takes all it is given, so that a full disk
// ends no command.
func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.log == nil && o.err == nil && len(o.tail)+len(p) > keptTail {
		o.open()
	}
	if o.log != nil && o.total < maxLog {
		if _, err := o.log.Write(p[:min(int64(len(p)), maxLog-o.total)]); err != nil {
			o.err = err
		}
	}
	o.total += int64(len(p))
	o.head = append(o.head, p[:min(len(p), keptHead-len(o.head))]...)
	if o.tail = append(o.tail, p...); len(o.tail) > 2*keptTail {
		o.tail = append(o.tail[:0], o.tail[len(o.tail)-keptTail:]...)
	}
	if o.live != nil {
		text := append(o.held, p...)
		whole := wholeText(text)
		o.held = append([]byte(nil), text[whole:]...)
		if shown := clean(string(text[:whole])); shown != "" {
			o.live(shown)
		}
	}
	return len(p), nil
}

// open begins the file with what is in memory, which is all there was.
func (o *output) open() {
	if o.err = os.MkdirAll(filepath.Dir(o.path), 0o700); o.err != nil {
		return
	}
	if o.log, o.err = os.OpenFile(o.path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); o.err == nil {
		_, o.err = o.log.Write(o.tail)
	}
}

// quiet ends what is told live, when nobody waits for the command any more.
func (o *output) quiet() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.live, o.held = nil, nil
}

// written is how many bytes were written by now.
func (o *output) written() int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.total
}

// lastLine is the line that is not ended yet, as far as it is not longer than
// so many characters.
func (o *output) lastLine(most int) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	line := o.tail[bytes.LastIndexByte(o.tail, '\n')+1:]
	shown := []rune(strings.TrimSpace(clean(string(line[max(0, len(line)-most*utf8.UTFMax):]))))
	return string(shown[max(0, len(shown)-most):])
}

func (o *output) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.log == nil {
		return
	}
	if err := o.log.Close(); o.err == nil {
		o.err = err
	}
}

// since is the text written after the first from bytes, short enough for
// the model, and how much was written by now.
func (o *output) since(from int64) (text string, total int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fresh := o.total - from
	switch {
	case fresh == 0:
		return "", o.total
	case fresh <= int64(len(o.tail)) && fresh <= maxText:
		return clean(string(o.tail[int64(len(o.tail))-fresh:])), o.total
	}
	var head string
	room := maxText
	if from == 0 {
		head = clean(string(o.head)) + "\n"
		room -= len(o.head)
	}
	end := o.tail[len(o.tail)-min(room, len(o.tail)):]
	left := fresh - int64(len(end))
	if from == 0 {
		left -= int64(len(o.head))
	}
	where := ""
	switch {
	case o.err != nil:
		where = fmt.Sprintf(" They could not be kept: %v.", o.err)
	case o.log != nil && o.total > maxLog:
		where = fmt.Sprintf(" The first %d bytes of the output are in %s.", maxLog, o.path)
	case o.log != nil:
		where = " The whole output is in " + o.path + "."
	}
	return without(left, head, where, clean(string(end))), o.total
}

// without is an output of which so many bytes between head and end are left
// out, which are where says.
func without(left int64, head, where, end string) string {
	return fmt.Sprintf("%s[%d bytes are left out here.%s]\n%s", head, left, where, end)
}

// Bounded is the output of a command that ran elsewhere, as the model reads
// that of its own: as it shows on a screen, and without its middle when it is
// long.
func Bounded(text string) string {
	if text = clean(text); len(text) <= maxText {
		return text
	}
	head := keptHead
	for !utf8.RuneStart(text[head]) {
		head--
	}
	end := len(text) - (maxText - keptHead)
	for !utf8.RuneStart(text[end]) {
		end++
	}
	return without(int64(end-head), text[:head]+"\n", "", text[end:])
}

// controls are the escape sequences of terminals, and the characters that
// show nothing.
var controls = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[PX^_][^\x1b]*\x1b\\\\|[ -/]+[0-~]|[0-OQ-WYZ\\\\\x60a-~])|[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")

// clean is output as it reads on a screen: without colours, and with only
// the last of what was written over the same line.
func clean(text string) string {
	text = controls.ReplaceAllString(strings.ToValidUTF8(text, string(utf8.RuneError)), "")
	if !strings.Contains(text, "\r") {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		lines[i] = line[strings.LastIndexByte(line, '\r')+1:]
	}
	return strings.Join(lines, "\n")
}

const maxEscape = 256

// wholeText is how much of text ends no character and no escape sequence in
// the middle.
func wholeText(text []byte) int {
	end := len(text)
	for i := end - 1; i >= max(0, end-utf8.UTFMax); i-- {
		if utf8.RuneStart(text[i]) {
			if !utf8.FullRune(text[i:]) {
				end = i
			}
			break
		}
	}
	last := strings.LastIndexByte(string(text[max(0, end-maxEscape):end]), 0x1b)
	if last < 0 {
		return end
	}
	at := max(0, end-maxEscape) + last
	if match := controls.Find(text[at:end]); len(match) == 1 {
		return at
	}
	return end
}
