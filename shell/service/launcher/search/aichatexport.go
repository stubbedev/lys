package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// renderChatMarkdown formats a chat as Markdown with its metadata and
// transcript, as exported from the launcher.
func renderChatMarkdown(chat AIChat) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", chatShownTitle(chat))
	if chat.Provider != "" {
		fmt.Fprintf(&b, "- Provider: %s\n", chat.Provider)
	}
	if chat.Model != "" {
		fmt.Fprintf(&b, "- Model: %s\n", chat.Model)
	}
	if chat.Pinned {
		b.WriteString("- Pinned: yes\n")
	}
	if !chat.Created.IsZero() {
		fmt.Fprintf(&b, "- Created: %s\n", chat.Created.UTC().Format(time.RFC3339))
	}
	if !chat.Updated.IsZero() {
		fmt.Fprintf(&b, "- Updated: %s\n", chat.Updated.UTC().Format(time.RFC3339))
	}
	b.WriteString("\n")
	if len(chat.Messages) == 0 {
		return b.String()
	}
	b.WriteString("---\n\n")
	for _, m := range chat.Messages {
		role := m.Role
		switch m.Role {
		case "user":
			role = shelllocale.T("launcher-ai-role-you")
		case "assistant":
			role = shelllocale.T("launcher-ai-role-ai")
		case "tool":
			if m.Name != "" {
				role = shelllocale.T("launcher-ai-role-tool-named", i18n.Str("name", m.Name))
			} else {
				role = shelllocale.T("launcher-ai-role-tool")
			}
			if m.Status != "" {
				role += " [" + toolStatusLabel(m.Status) + "]"
			}
		case "error":
			role = shelllocale.T("launcher-ai-role-error")
		}
		fmt.Fprintf(&b, "### %s\n\n", role)
		for _, path := range m.Pictures {
			fmt.Fprintf(&b, "![%s](<%s>)\n\n", shelllocale.T("launcher-ai-picture"), path)
		}
		if m.Content != "" {
			b.WriteString(m.Content)
			b.WriteString("\n\n")
		}
		for _, c := range m.ToolCalls {
			fmt.Fprintf(&b, "- Tool call `%s`: `%s`\n", c.Name, toolArgsForDisplay(c))
		}
		if len(m.ToolCalls) > 0 {
			b.WriteString("\n")
		}
		if m.Stopped {
			fmt.Fprintf(&b, "_%s_\n\n", shelllocale.T("launcher-ai-stopped"))
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func chatRowSubtitle(chat AIChat) string {
	parts := []string{shelllocale.T("launcher-ai-chat-subtitle")}
	if chat.Provider != "" {
		parts = []string{chat.Provider, chat.Model}
	}
	if chat.Pinned {
		parts = append(parts, shelllocale.T("launcher-clipboard-pinned"))
	}
	if !chat.Updated.IsZero() {
		parts = append(parts, shelllocale.Desktop().DateTime(chat.Updated))
	}
	return i18n.Detail(parts...)
}
