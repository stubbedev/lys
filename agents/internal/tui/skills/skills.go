// Package skills implements the Agent Skills open standard.
// See https://agentskills.io for the specification.
package skills

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/stubbedev/lys/agents/internal/tui/discovery"
	"github.com/stubbedev/lys/agents/internal/tui/stringext"
)

const (
	MaxNameLength          = 64
	MaxDescriptionLength   = 1024
	MaxCompatibilityLength = 500
)

var namePattern = regexp.MustCompile(`^[\p{L}\p{N}]+(-[\p{L}\p{N}]+)*$`)

// Skill represents a parsed SKILL.md file.
type (
	Skill struct {
		Name        string `yaml:"name" json:"name"`
		Description string `yaml:"description" json:"description"`
		// ArgumentHint mirrors the Claude Code field: what to type after the
		// skill's name when invoking it, shown greyed out in the picker.
		ArgumentHint  string         `yaml:"argument-hint,omitempty" json:"argument_hint,omitempty"`
		Compatibility string         `yaml:"compatibility,omitempty" json:"compatibility,omitempty"`
		Metadata      map[string]any `yaml:"metadata,omitempty" json:"metadata,omitempty"`
		Instructions  string         `yaml:"-" json:"instructions"`
		Path          string         `yaml:"-" json:"path"`
		SkillFilePath string         `yaml:"-" json:"skill_file_path"`
	}
)

const (
	// StateNormal indicates the skill was parsed and validated successfully.
	StateNormal = discovery.StateNormal
	// StateError indicates discovery encountered a scan/parse/validate error.
	StateError = discovery.StateError
)

// SkillState represents the latest discovery status of a skill file.
type (
	SkillState = discovery.State
)

// Event is published when skill discovery completes.
type (
	Event struct {
		States []*SkillState
	}
)

// Validate checks if the skill meets spec requirements.
func (s *Skill) Validate() error {
	var errs []error

	if s.Name == "" {
		errs = append(errs, errors.New("name is required"))
	} else {
		if len(s.Name) > MaxNameLength {
			errs = append(errs, fmt.Errorf("name exceeds %d characters", MaxNameLength))
		}
		// Compare in NFC form so that names written in one Unicode
		// normalization match directories stored in another (e.g. macOS
		// reports NFD filenames).
		name := norm.NFC.String(s.Name)
		if !namePattern.MatchString(name) {
			errs = append(errs, errors.New("name must be alphanumeric with hyphens, no leading/trailing/consecutive hyphens"))
		}
		if s.Path != "" && !strings.EqualFold(norm.NFC.String(filepath.Base(s.Path)), name) {
			errs = append(errs, fmt.Errorf("name %q must match directory %q", s.Name, filepath.Base(s.Path)))
		}
	}

	if s.Description == "" {
		errs = append(errs, errors.New("description is required"))
	} else if len(s.Description) > MaxDescriptionLength {
		errs = append(errs, fmt.Errorf("description exceeds %d characters", MaxDescriptionLength))
	}

	if len(s.Compatibility) > MaxCompatibilityLength {
		errs = append(errs, fmt.Errorf("compatibility exceeds %d characters", MaxCompatibilityLength))
	}

	return errors.Join(errs...)
}

// FormatInvocationWithArgs is FormatInvocation for a skill invoked with
// arguments ("/review 1234"). As in Claude Code, $ARGUMENTS in the
// instructions is replaced by them. They also ride in an <arguments>
// element, which is what a skill without the placeholder reads and what
// the transcript shows.
func (s *Skill) FormatInvocationWithArgs(args string) string {
	args = strings.TrimSpace(args)
	return s.formatInvocation(strings.ReplaceAll(s.Instructions, ArgumentsPlaceholder, args), args)
}

func (s *Skill) formatInvocation(instructions, args string) string {
	var sb strings.Builder
	sb.WriteString("<loaded_skill>\n")
	fmt.Fprintf(&sb, "  <name>%s</name>\n", stringext.EscapeXML(s.Name))
	fmt.Fprintf(&sb, "  <description>%s</description>\n", stringext.EscapeXML(s.Description))
	fmt.Fprintf(&sb, "  <location>%s</location>\n", stringext.EscapeXML(s.SkillFilePath))
	sb.WriteString("  <instructions>\n")
	sb.WriteString(stringext.EscapeXML(instructions))
	sb.WriteString("\n  </instructions>\n")
	if args != "" {
		fmt.Fprintf(&sb, "  <arguments>%s</arguments>\n", stringext.EscapeXML(args))
	}
	sb.WriteString("</loaded_skill>")
	return sb.String()
}

// ArgumentsPlaceholder is the Claude Code placeholder for the text typed
// after a skill's or command's name: "/review 1234 focus on auth" hands
// "1234 focus on auth" to $ARGUMENTS.
const (
	ArgumentsPlaceholder = "$ARGUMENTS"
)
