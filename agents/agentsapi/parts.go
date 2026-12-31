package agentsapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
)

// Part is one piece of a message: Text, Said, Ran, Reasoning, File,
// Call or Result.
type Part interface{ PartKind() string }

// Text is what a message says.
type Text struct {
	Text string `json:"text"`
	// Instructions is the file of instructions that it repeats, "" for none.
	Instructions string `json:"instructions,omitempty"`
}

// Said is what another session said.
type Said struct {
	By   Peer   `json:"by"`
	Text string `json:"text"`
}

// Reasoning is what a model thought, as far as its provider shows it.
type Reasoning struct {
	Text string        `json:"text"`
	Took time.Duration `json:"took,omitempty"`
}

// File is a picture or a text file.
type File struct {
	Name string `json:"name,omitempty"`
	MIME string `json:"mime"`
	Data []byte `json:"data"`
	// Size is how many bytes Data has where it is left out, as it is in the
	// messages of a session: Sessions.File gives the whole.
	Size int `json:"size,omitempty"`
}

// pictureTypes are the types of picture that every provider reads.
var pictureTypes = []string{mediatype.PNG, mediatype.JPEG, mediatype.GIF, mediatype.WebP}

// IsPicture reports a picture that a model can look at.
func (f File) IsPicture() bool { return slices.Contains(pictureTypes, f.MIME) }

func (f File) light() File {
	f.Size, f.Data = max(f.Size, len(f.Data)), nil
	return f
}

// Light is p without the data of its files.
func Light(p Part) Part {
	switch p := p.(type) {
	case File:
		return p.light()
	case Result:
		p.Files = slices.Clone(p.Files)
		for i, f := range p.Files {
			p.Files[i] = f.light()
		}
		return p
	}
	return p
}

// Light are the parts without the data of their files.
func (p Parts) Light() Parts {
	out := slices.Clone(p)
	for i, one := range out {
		out[i] = Light(one)
	}
	return out
}

// Call is a tool the model wants to run.
type Call struct {
	ID   CallID `json:"id"`
	Tool string `json:"tool"`
	// Args is the JSON of its arguments, as far as it is written.
	Args string `json:"args"`
	// Incomplete is a call the answer ended in the middle of, which never
	// runs.
	Incomplete bool `json:"incomplete,omitempty"`
}

// Status is how a tool call ended.
type Status string

// The statuses of a result. StatusUnknown is a call the service ended during.
const (
	StatusOK        Status = "ok"
	StatusFailed    Status = "failed"
	StatusDenied    Status = "denied"
	StatusCancelled Status = "cancelled"
	StatusUnknown   Status = "unknown"
)

// Failed reports a result that tells the model of a failure.
func (s Status) Failed() bool { return s != StatusOK }

// Result is what a tool gave.
type Result struct {
	Call   CallID `json:"call"`
	Status Status `json:"status"`
	// Text is what the model reads.
	Text  string `json:"text"`
	Files []File `json:"files,omitempty"`
	// Detail is what an interface shows of it, which the model does not
	// read.
	Detail Detail `json:"detail,omitzero"`
	// Took is how long it ran.
	Took time.Duration `json:"took,omitempty"`
}

// Detail is what a tool reports to an interface. What does not apply is
// empty.
type Detail struct {
	// Action is what the call did or would have done, as the user is told; ""
	// for one that asked for nothing that can be done.
	Action string `json:"action,omitempty"`
	// Note is what else the user is to know of it.
	Note string `json:"note,omitempty"`
	// Command is the command it runs, in the folder Dir.
	Command string `json:"command,omitempty"`
	Dir     string `json:"dir,omitempty"`
	// Path is the file it read or changed.
	Path string `json:"path,omitempty"`
	// Diff is what it changed, as unified diff text, with how many lines it
	// added and removed.
	Diff    string `json:"diff,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
	// Changed are the files when it changed more than one, which Path and Diff
	// do not tell of then.
	Changed []ChangedFile `json:"changed,omitempty"`
	// Exit is the exit status of a command that ended.
	Exit *int `json:"exit,omitempty"`
	// Job is the background job a command became.
	Job JobID `json:"job,omitempty"`
	// Spilled is the file that holds the whole of a result too long for the
	// model.
	Spilled string `json:"spilled,omitempty"`
	// Agent is the session of the agent that it started or was about.
	Agent SessionID `json:"agent,omitempty"`
	// Hooks are what hooks did before and after it ran.
	Hooks []HookRun `json:"hooks,omitempty"`
}

// Changes are the files that it changed, each with its lines.
func (d Detail) Changes() []ChangedFile {
	if d.Added+d.Removed == 0 || d.Path == "" {
		return d.Changed
	}
	return []ChangedFile{{Path: d.Path, Added: d.Added, Removed: d.Removed}}
}

const (
	partText      = "text"
	partSaid      = "said"
	partReasoning = "reasoning"
	partFile      = "file"
	partCall      = "call"
	partResult    = "result"
)

// PartKind implements Part.
func (Text) PartKind() string { return partText }

// PartKind implements Part.
func (Said) PartKind() string { return partSaid }

// PartKind implements Part.
func (Reasoning) PartKind() string { return partReasoning }

// PartKind implements Part.
func (File) PartKind() string { return partFile }

// PartKind implements Part.
func (Call) PartKind() string { return partCall }

// PartKind implements Part.
func (Result) PartKind() string { return partResult }

func decodePart[P Part](data json.RawMessage) (Part, error) {
	var p P
	err := json.Unmarshal(data, &p)
	return p, err
}

var partVariants = variants[Part]{
	partText: decodePart[Text], partSaid: decodePart[Said], partRan: decodePart[Ran], partReasoning: decodePart[Reasoning], partFile: decodePart[File],
	partCall: decodePart[Call], partResult: decodePart[Result],
}

// MarshalPart encodes p with its kind.
func MarshalPart(p Part) ([]byte, error) { return encodeTagged(p.PartKind(), p) }

// UnmarshalPart decodes what MarshalPart encoded.
func UnmarshalPart(data []byte) (Part, error) { return partVariants.decode("a message part", data) }

// Parts are the parts of a message in order.
type Parts []Part

// MarshalJSON implements json.Marshaler.
func (p Parts) MarshalJSON() ([]byte, error) {
	list := make([]json.RawMessage, len(p))
	for i, part := range p {
		data, err := MarshalPart(part)
		if err != nil {
			return nil, err
		}
		list[i] = data
	}
	return json.Marshal(list)
}

// UnmarshalJSON implements json.Unmarshaler.
func (p *Parts) UnmarshalJSON(data []byte) error {
	var list []json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	out := make(Parts, len(list))
	for i, raw := range list {
		part, err := UnmarshalPart(raw)
		if err != nil {
			return err
		}
		out[i] = part
	}
	*p = out
	return nil
}

// Extend is p with text appended to what it streams: the text of a Text or
// a Reasoning, the arguments of a Call. Offset is where text belongs; what
// p holds past it is replaced, so a delta may be applied twice.
func Extend(p Part, offset int, text string) (Part, error) {
	grow := func(have string) (string, error) {
		if offset < 0 || offset > len(have) {
			return "", fmt.Errorf("text at %d of a part that holds %d bytes", offset, len(have))
		}
		if end := offset + len(text); end < len(have) {
			return have, nil
		}
		return have[:offset] + text, nil
	}
	var err error
	switch v := p.(type) {
	case Text:
		v.Text, err = grow(v.Text)
		return v, err
	case Reasoning:
		v.Text, err = grow(v.Text)
		return v, err
	case Call:
		v.Args, err = grow(v.Args)
		return v, err
	default:
		return p, fmt.Errorf("a part of kind %q does not stream", p.PartKind())
	}
}
