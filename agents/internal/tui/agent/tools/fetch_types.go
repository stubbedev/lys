package tools

import (
	"github.com/stubbedev/lys/agents/internal/tui/toolname"
)

// ResearchToolName is the name of the research tool.
const (
	ResearchToolName = toolname.Research
)

// WebSearchToolName is the name of the web_search tool.
const (
	WebSearchToolName = toolname.WebSearch
)

// ResearchParams defines the parameters for the research tool.
type (
	ResearchParams struct {
		URL    string `json:"url,omitempty" description:"A page to start from. Leave it out to start from a web search instead"`
		Prompt string `json:"prompt" description:"The question to answer, or what to find and extract"`
	}
)

// WebSearchParams defines the parameters for the web_search tool.
type (
	WebSearchParams struct {
		Query string `json:"query" description:"The search query to find information on the web"`
	}
)

// FetchParams defines the parameters for the fetch tool.
type (
	FetchParams struct {
		URL      string `json:"url" description:"The URL to fetch content from"`
		Format   string `json:"format,omitempty" description:"How to return the content: markdown (default, boilerplate stripped), text, or html"`
		Timeout  int    `json:"timeout,omitempty" description:"Optional timeout in seconds (max 600 when downloading, 120 otherwise)"`
		Offset   int    `json:"offset,omitempty" description:"Line of the converted content to start at (0-based)"`
		Limit    int    `json:"limit,omitempty" description:"Maximum number of lines to return"`
		Find     string `json:"find,omitempty" description:"Regular expression; return only the matching lines, numbered, with two lines of context around each"`
		FileName string `json:"file_name,omitempty" description:"File name to save as when download is true. Defaults to the name in the URL"`
	}
)
