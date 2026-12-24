package devicechoice

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/v4l2"
)

// DeviceChoice is DeviceChoice: ID is what the recorder consumes (""
// is the default or automatic entry), Label what a picker shows.
type DeviceChoice struct {
	ID, Label string
}

// Source is an audio input as the microphone pickers see it.
type Source struct {
	Name, Description string
	// Monitor is a sink's monitor, never a microphone.
	Monitor bool
}

// MicrophoneChoices is microphone_sources: "Default", then every
// named non-monitor source by description (else name).
func MicrophoneChoices(sources []Source) []DeviceChoice {
	choices := []DeviceChoice{{"", "Default"}}
	for _, s := range sources {
		if s.Name == "" || s.Monitor {
			continue
		}
		label := s.Description
		if label == "" {
			label = s.Name
		}
		choices = append(choices, DeviceChoice{s.Name, label})
	}
	return choices
}

// Cameras is cameras(): "Automatic", then one entry per distinct card
// name at its lowest capture node. A system without the video4linux
// class has no cameras; any other failure to list them is an error.
func Cameras() ([]DeviceChoice, error) {
	return cameras(kernfs.Classes+"/"+kernfs.Video4Linux, v4l2.CaptureCard)
}

// NoCameras is the camera list before any camera is known: automatic alone.
func NoCameras() []DeviceChoice { return []DeviceChoice{{"", "Automatic"}} }

// cameras lists the nodes from sysDir (/sys/class/video4linux) and
// probes them in /dev.
func cameras(sysDir string, probe func(path string) (string, bool)) ([]DeviceChoice, error) {
	choices := NoCameras()
	nodes, err := v4l2.Nodes(sysDir, kernfs.Dev)
	if errors.Is(err, fs.ErrNotExist) {
		return choices, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the cameras: %w", err)
	}
	seen := map[string]bool{}
	for _, path := range nodes {
		card, ok := probe(path)
		if !ok || seen[card] {
			continue
		}
		seen[card] = true
		choices = append(choices, DeviceChoice{path, card})
	}
	return choices, nil
}

// ChoiceIndex is index_of: the saved id's index, else the default 0.
func ChoiceIndex(choices []DeviceChoice, id string) int {
	return max(slices.IndexFunc(choices, func(c DeviceChoice) bool { return c.ID == id }), 0)
}

// ChoiceLabels are the picker rows.
func ChoiceLabels(choices []DeviceChoice) []string {
	labels := make([]string, len(choices))
	for i, c := range choices {
		labels[i] = c.Label
	}
	return labels
}

// WithSaved keeps a saved device the list does not offer (unplugged,
// or not enumerated yet) selectable: it is appended, labelled by its
// id. The default "" needs no entry.
func WithSaved(choices []DeviceChoice, id string) []DeviceChoice {
	if id == "" || slices.ContainsFunc(choices, func(c DeviceChoice) bool { return c.ID == id }) {
		return choices
	}
	return append(slices.Clip(choices), DeviceChoice{id, id})
}
