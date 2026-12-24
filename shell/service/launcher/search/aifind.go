package search

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/mcp"
)

const (
	findToolName = "tool_find"
	addToolName  = "tool_add"
	// aiFoundMax is how many tools a search tells of.
	aiFoundMax = 15
)

// AIToolGroup is the tools for one part of the desktop.
type AIToolGroup struct {
	Name    string
	Summary string
	Tools   []AITool
}

// aiToolbox is every tool that the rules allow in one round of a chat. The
// model is offered those that it added to the chat, and the two that find and
// add them: all of them cost tokens on every turn.
type aiToolbox struct {
	groups []AIToolGroup
	// added is the tools that were added to the chat, the last one last.
	added []string
	// limit is how many tools the provider takes, 0 for no known limit.
	limit int
}

var addTool = AITool{
	Name:        addToolName,
	Description: "Add tools that " + findToolName + " told of to this conversation. They can be called from the next message on.",
	InputSchema: map[string]any{
		"type":       "object",
		"properties": map[string]any{"tools": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The names of the tools"}},
		"required":   []string{"tools"},
	},
	Public: mcp.Public{Arguments: []string{"tools"}, Result: true},
}

func (b aiToolbox) findTool() AITool {
	names := make([]string, len(b.groups))
	for i, g := range b.groups {
		names[i] = g.Name
	}
	return AITool{
		Name:        findToolName,
		Description: "Find the tools that read from and control this desktop. One that is found is called after " + addToolName + " added it. The groups of tools are " + strings.Join(names, ", ") + ".",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"words": map[string]any{"type": "string", "description": "What the tool is to do, or a group to list all of its tools; leave it out to list the groups"}},
			"required":   []string{},
		},
		Public: mcp.Public{Arguments: []string{"words"}, Result: true},
	}
}

func (b aiToolbox) finders() []AITool { return []AITool{b.findTool(), addTool} }

// offered is the tools that the model gets with a request.
func (b aiToolbox) offered() []AITool {
	if len(b.groups) == 0 {
		return nil
	}
	offered := b.finders()
	for _, name := range b.fitting(b.added) {
		tool, _ := b.tool(name)
		offered = append(offered, tool)
	}
	return offered
}

func (b aiToolbox) tool(name string) (AITool, bool) {
	for _, g := range b.groups {
		for _, tool := range g.Tools {
			if tool.Name == name {
				return tool, true
			}
		}
	}
	return AITool{}, false
}

// fitting is the tools there are among names, each once. Of more than the
// provider takes it is the last ones.
func (b aiToolbox) fitting(names []string) []string {
	var fitting []string
	for _, name := range slices.Backward(names) {
		if b.limit > 0 && len(fitting) == b.limit-len(b.finders()) {
			break
		}
		if _, ok := b.tool(name); ok && !slices.Contains(fitting, name) {
			fitting = append(fitting, name)
		}
	}
	slices.Reverse(fitting)
	return fitting
}

// publicOf is the Public of the tool called name, which is nothing for one
// that there is not.
func (b aiToolbox) publicOf(name string) mcp.Public {
	for _, tool := range b.finders() {
		if tool.Name == name {
			return tool.Public
		}
	}
	tool, _ := b.tool(name)
	return tool.Public
}

// finds reports a tool that the toolbox answers itself.
func finds(name string) bool { return name == findToolName || name == addToolName }

// answer is the answer to a call of a tool that finds, and the tools that the
// call adds to the chat.
func (b aiToolbox) answer(name string, args json.RawMessage) (text string, added []string, err error) {
	var asked struct {
		Words string   `json:"words"`
		Tools []string `json:"tools"`
	}
	if err := json.Unmarshal(args, &asked); err != nil {
		return "", nil, fmt.Errorf("read the arguments of %s: %w", name, err)
	}
	var found any
	switch {
	case len(b.groups) == 0:
		return "", nil, fmt.Errorf("%w: %s", mcp.ErrUnknownTool, name)
	case name == addToolName:
		result := b.add(asked.Tools)
		if len(result.Added) == 0 {
			return "", nil, fmt.Errorf("%w: %q", mcp.ErrUnknownTool, asked.Tools)
		}
		found, added = result, result.Added
	case strings.TrimSpace(asked.Words) == "":
		found = b.listed()
	default:
		found = b.search(asked.Words)
	}
	raw, err := json.Marshal(found)
	return string(raw), added, err
}

type aiAddedTools struct {
	Added   []string `json:"added"`
	Unknown []string `json:"unknown,omitempty"`
	// Removed is those that the provider takes no more beside the added ones.
	Removed []string `json:"removed,omitempty"`
}

func (b aiToolbox) add(names []string) aiAddedTools {
	before, after := b.fitting(b.added), b.fitting(slices.Concat(b.added, names))
	var result aiAddedTools
	for _, name := range names {
		if slices.Contains(after, name) {
			result.Added = append(result.Added, name)
		} else if _, ok := b.tool(name); !ok {
			result.Unknown = append(result.Unknown, name)
		}
	}
	for _, name := range before {
		if !slices.Contains(after, name) {
			result.Removed = append(result.Removed, name)
		}
	}
	return result
}

type aiListedGroups struct {
	Groups []aiListedGroup `json:"groups"`
}

type aiListedGroup struct {
	Name  string `json:"name"`
	About string `json:"about"`
	Tools int    `json:"tools"`
}

func (b aiToolbox) listed() aiListedGroups {
	listed := aiListedGroups{Groups: make([]aiListedGroup, len(b.groups))}
	for i, g := range b.groups {
		listed.Groups[i] = aiListedGroup{Name: g.Name, About: g.Summary, Tools: len(g.Tools)}
	}
	return listed
}

type aiFoundTools struct {
	Tools []aiFoundTool `json:"tools"`
	// More is how many others there are that fit less well.
	More int `json:"more,omitempty"`
}

type aiFoundTool struct {
	Name string `json:"name"`
	Does string `json:"does"`
}

func (t AITool) found() aiFoundTool {
	does, _, _ := strings.Cut(t.Description, ". ")
	return aiFoundTool{Name: t.Name, Does: does}
}

// How much a word says about a tool by where it is.
const (
	inToolName     = 3
	inDescription  = 2
	inGroupSummary = 1
)

// search is every tool of the group that words name, else the tools that fit
// words best. A word that few tools have counts for more than one of many.
func (b aiToolbox) search(words string) aiFoundTools {
	found := aiFoundTools{Tools: []aiFoundTool{}}
	asked := splitWords(words)
	type candidate struct {
		tool   AITool
		places []int
		score  float64
	}
	var candidates []candidate
	having := make([]int, len(asked))
	for _, g := range b.groups {
		if len(asked) == 1 && asked[0] == g.Name {
			for _, tool := range g.Tools {
				found.Tools = append(found.Tools, tool.found())
			}
			return found
		}
		about := splitWords(g.Summary)
		for _, tool := range g.Tools {
			name, does := splitWords(tool.Name), splitWords(tool.Description)
			c := candidate{tool: tool, places: make([]int, len(asked))}
			for i, word := range asked {
				switch {
				case hasWord(name, word):
					c.places[i] = inToolName
				case hasWord(does, word):
					c.places[i] = inDescription
				case hasWord(about, word):
					c.places[i] = inGroupSummary
				default:
					continue
				}
				having[i]++
			}
			candidates = append(candidates, c)
		}
	}
	for i := range candidates {
		for j, place := range candidates[i].places {
			if place > 0 {
				candidates[i].score += float64(float64(place) * math.Log1p(float64(len(candidates))/float64(having[j])))
			}
		}
	}
	candidates = slices.DeleteFunc(candidates, func(c candidate) bool { return c.score == 0 })
	slices.SortStableFunc(candidates, func(a, b candidate) int { return cmp.Compare(b.score, a.score) })
	for _, c := range candidates[:min(len(candidates), aiFoundMax)] {
		found.Tools = append(found.Tools, c.tool.found())
	}
	found.More = len(candidates) - len(found.Tools)
	return found
}

func splitWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// hasWord reports whether words has word, the start of it or an inflection.
func hasWord(words []string, word string) bool {
	return slices.ContainsFunc(words, func(other string) bool {
		short, long := word, other
		if len(short) > len(long) {
			short, long = long, short
		}
		return short == long || strings.HasPrefix(long, short) && (len(short) >= 4 || len(short) == 3 && len(long) == 4)
	})
}

// toolsAdded is the tools that the calls in messages added to their chat.
func toolsAdded(messages []AIChatMessage) []string {
	var added []string
	for _, m := range messages {
		added = append(added, m.Added...)
	}
	return added
}
