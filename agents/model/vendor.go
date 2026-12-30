package model

import (
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// vendor is what a service wants otherwise than OpenAI of a request in its Chat
// Completions. What it answers otherwise is read of any.
type vendor struct {
	// domains are those of its addresses.
	domains []string
	// think asks for an effort that is not the default, where that is no
	// reasoning_effort alone. Resent is that an earlier thought goes along.
	think func(out *chatRequest, resent bool)
	// takesReasoning is that a thought which came as "reasoning" goes back so.
	takesReasoning bool
}

var vendors = []vendor{
	{domains: []string{"openrouter.ai"}, takesReasoning: true, think: func(out *chatRequest, _ bool) {
		if out.Effort != agentsapi.EffortDefault {
			out.Reasoning, out.Effort = &chatReasoning{Effort: out.Effort}, ""
		}
	}},
	{domains: []string{"together.ai", "together.xyz"}, takesReasoning: true, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortNone {
			out.Reasoning, out.Effort = &chatReasoning{Enabled: new(false)}, ""
		}
	}},
	{domains: []string{"cerebras.ai"}, takesReasoning: true},
	{domains: []string{"deepseek.com"}, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortNone {
			out.Thinking, out.Effort = &chatThinking{Type: thinkingOff}, ""
		}
	}},
	{domains: []string{"z.ai", "bigmodel.cn"}, think: func(out *chatRequest, resent bool) {
		switch {
		case out.Effort == agentsapi.EffortNone:
			out.Thinking, out.Effort = &chatThinking{Type: thinkingOff}, ""
		case out.Effort != agentsapi.EffortDefault || resent:
			out.Thinking = &chatThinking{Type: thinkingOn}
		}
		if resent {
			out.Thinking.Clear = new(false)
		}
	}},
	{domains: []string{"aliyuncs.com"}, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortDefault {
			return
		}
		out.EnableThinking = new(out.Effort != agentsapi.EffortNone)
		if out.Effort == agentsapi.EffortNone {
			out.Effort = ""
		}
	}},
}

const (
	thinkingOn  = "enabled"
	thinkingOff = "disabled"
)

// vendorAt is who answers at a host, one that wants nothing of its own where
// that is unknown.
func vendorAt(host string) vendor {
	for _, v := range vendors {
		for _, domain := range v.domains {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return v
			}
		}
	}
	return vendor{}
}
