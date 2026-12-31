package model

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/agents/model/copilot"
	"github.com/stubbedev/lys/desktop/config"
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
	// bearer is that the key goes as a bearer token in Anthropic's format too.
	bearer bool
	// headers go with every request, and those of turn with one for an answer.
	headers map[string]string
	turn    func(req Request) map[string]string
	// lists is where the models of the service at base are listed, nil for there.
	lists func(base string) string
	// proves is what answers only who has a key, for a service that lists its
	// models to anyone.
	proves string
}

const (
	appName    = "lys"
	appAddress = "https://github.com/stubbedev/lys"
)

// attribution names lys to the gateways that count what each app asks.
var attribution = map[string]string{"HTTP-Referer": appAddress, "X-Title": appName}

// reasoningEffort has the effort within "reasoning".
func reasoningEffort(out *chatRequest, _ bool) {
	if out.Effort != agentsapi.EffortDefault {
		out.Reasoning, out.Effort = &chatReasoning{Effort: out.Effort}, ""
	}
}

// Headers are those that lys itself sends with every request to the provider cfg.
func Headers(cfg config.LauncherAIProvider) map[string]string {
	at, err := url.Parse(cfg.BaseURLOrDefault())
	if err != nil {
		return nil
	}
	return maps.Clone(vendorAt(at.Hostname()).headers)
}

var vendors = []vendor{
	{domains: []string{"openrouter.ai"}, takesReasoning: true, headers: attribution, think: reasoningEffort, proves: "/key"},
	{domains: []string{"ai-gateway.vercel.sh"}, takesReasoning: true, headers: attribution, think: reasoningEffort, proves: "/credits"},
	{domains: []string{"huggingface.co"}, headers: attribution},
	{domains: []string{"io.solutions"}, think: reasoningEffort},
	{domains: []string{"baseten.co"}, think: func(out *chatRequest, _ bool) {
		if out.Effort != agentsapi.EffortDefault {
			out.Template = &chatTemplate{EnableThinking: out.Effort != agentsapi.EffortNone}
		}
	}},
	{domains: []string{"minimax.io", "minimaxi.com"}, bearer: true},
	{domains: []string{"opencode.ai"}, lists: openCodeLists, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortDefault || !strings.HasPrefix(out.Model, "minimax") {
			return
		}
		out.Thinking = &chatThinking{Type: thinkingOff}
		if out.Effort != agentsapi.EffortNone {
			out.Thinking.Type, out.Split = string(ThinkingAdaptive), true
		}
		out.Effort = ""
	}},
	{domains: []string{copilot.Domain}, bearer: true, headers: copilot.Headers, turn: copilotTurn},
	{domains: []string{"together.ai", "together.xyz"}, takesReasoning: true, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortNone {
			out.Reasoning, out.Effort = &chatReasoning{Enabled: new(false)}, ""
		}
	}},
	{domains: []string{"cerebras.ai"}, takesReasoning: true, headers: map[string]string{"X-Cerebras-3rd-Party-Integration": appName}},
	{domains: []string{"deepseek.com"}, think: func(out *chatRequest, _ bool) {
		if out.Effort == agentsapi.EffortNone {
			out.Thinking, out.Effort = &chatThinking{Type: thinkingOff}, ""
		}
	}},
	{domains: []string{"z.ai", "bigmodel.cn"}, think: func(out *chatRequest, resent bool) {
		out.ToolStream = len(out.Tools) > 0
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

// openCodeLists is where OpenCode lists the models of a gateway, which has an
// address for each format.
func openCodeLists(base string) string {
	if gateway, ok := strings.CutSuffix(base, "/openai/v1"); ok {
		return gateway + catalogue.V1
	}
	return base
}

// copilotTurn says whether the user asks or the agent goes on, for which Copilot
// charges nothing, and that there are pictures to see.
func copilotTurn(req Request) map[string]string {
	out := map[string]string{"X-Initiator": "user"}
	if last := len(req.Messages) - 1; last >= 0 && len(spreadOf(req.Messages[last]).results) > 0 {
		out["X-Initiator"] = "agent"
	}
	for _, m := range req.Messages {
		s := spreadOf(m)
		if len(s.pictures) > 0 || slices.ContainsFunc(s.results, func(r agentsapi.Result) bool { return len(r.Files) > 0 }) {
			out["Copilot-Vision-Request"] = "true"
			break
		}
	}
	return out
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
