package model

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

// Offered is a model that a provider lists, with what is known of it.
type Offered struct {
	ID   string
	Info Info
}

// Try is Discover of a provider that may not be set up right: a key that it does
// not take is an error where the list would be anyone's.
func Try(ctx context.Context, cfg config.LauncherAIProvider, o Options) ([]Offered, error) {
	h, err := open(cfg, "", o)
	if err != nil {
		return nil, err
	}
	if h.vendor.proves != "" {
		if _, err := h.get(ctx, h.lists+h.vendor.proves, maxListBody); err != nil {
			return nil, err
		}
	}
	return h.discover(ctx, cfg)
}

// Discover are the models that the provider of cfg lists. What a server of
// models tells of them goes before what the catalogue knows, and the config
// before both.
func Discover(ctx context.Context, cfg config.LauncherAIProvider, o Options) ([]Offered, error) {
	h, err := open(cfg, "", o)
	if err != nil {
		return nil, err
	}
	return h.discover(ctx, cfg)
}

func (h *HTTP) discover(ctx context.Context, cfg config.LauncherAIProvider) ([]Offered, error) {
	ids, err := h.ids(ctx)
	if err != nil {
		return nil, err
	}
	told, err := h.details(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Offered, len(ids))
	for i, id := range ids {
		listed, _ := cfg.ModelByID(id)
		out[i] = Offered{ID: id, Info: Known(cfg, id).detailed(told[id]).configured(listed)}
	}
	return out, nil
}

// detail is what a server of models tells of one, zero for what it does not.
type detail struct {
	Window, MaxOutput int
	Sees              *bool
	Price             *config.LauncherAIModelPrice
}

// detailed is info with what the server of the model tells.
func (info Info) detailed(by detail) Info {
	info.Window, info.MaxOutput = cmp.Or(max(by.Window, 0), info.Window), cmp.Or(max(by.MaxOutput, 0), info.MaxOutput)
	if by.Sees != nil {
		info.Blind = !*by.Sees
	}
	if by.Price != nil {
		info.Price = priceOf(*by.Price)
	}
	return info
}

// server is how a server of models tells of those with ids, by their ids.
type server func(ctx context.Context, h *HTTP, ids []string) (map[string]detail, error)

var servers = map[config.LauncherProviderType]server{
	config.ProviderOllama:   ollamaTells,
	config.ProviderLMStudio: lmStudioTells,
	config.ProviderLlamaCpp: llamaCppTells,
	config.ProviderLiteLLM:  liteLLMTells,
	config.ProviderOMLX:     omlxTells,
}

// details are what the server at h tells of the models with ids. One that is too
// old to be asked tells nothing.
func (h *HTTP) details(ctx context.Context, ids []string) (map[string]detail, error) {
	tells, ok := servers[h.kind]
	if !ok || len(ids) == 0 {
		return nil, nil
	}
	out, err := tells(ctx, h, ids)
	if refused, ok := errors.AsType[*Error](err); ok && (refused.Status == http.StatusNotFound || refused.Status == http.StatusMethodNotAllowed) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read what %s tells of its models: %w", h.kind, err)
	}
	return out, nil
}

// root is where a server has what is its own, beside OpenAI's interface.
func (h *HTTP) root() string { return strings.TrimSuffix(h.base, catalogue.V1) }

func (h *HTTP) read(ctx context.Context, c call, out any) error {
	body, err := h.fetch(ctx, c, maxListBody)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// ollamaTells has the window that a model runs with, which is not the longest it
// was made for: that one the server cuts requests to without a word.
func ollamaTells(ctx context.Context, h *HTTP, ids []string) (map[string]detail, error) {
	var running struct {
		Models []struct {
			Name   string `json:"name"`
			Window int    `json:"context_length"`
		} `json:"models"`
	}
	if err := h.read(ctx, call{method: http.MethodGet, address: h.base + "/api/ps"}, &running); err != nil {
		return nil, err
	}
	out := make(map[string]detail, len(ids))
	for _, id := range ids {
		body, err := json.Marshal(map[string]string{"model": id})
		if err != nil {
			return nil, err
		}
		var got struct {
			Parameters string   `json:"parameters"`
			Can        []string `json:"capabilities"`
		}
		if err := h.read(ctx, call{method: http.MethodPost, address: h.base + "/api/show", body: body}, &got); err != nil {
			return out, err
		}
		var d detail
		for line := range strings.Lines(got.Parameters) {
			if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "num_ctx" {
				if n, err := strconv.Atoi(fields[1]); err == nil {
					d.Window = n
				}
			}
		}
		for _, m := range running.Models {
			if m.Name == id {
				d.Window = cmp.Or(m.Window, d.Window)
			}
		}
		if len(got.Can) > 0 {
			d.Sees = new(slices.Contains(got.Can, config.CapabilityVision))
		}
		out[id] = d
	}
	return out, nil
}

func lmStudioTells(ctx context.Context, h *HTTP, _ []string) (map[string]detail, error) {
	var got struct {
		Models []struct {
			Key    string `json:"key"`
			Most   int    `json:"max_context_length"`
			Loaded []struct {
				Config struct {
					Window int `json:"context_length"`
				} `json:"config"`
			} `json:"loaded_instances"`
			Can *struct {
				Vision bool `json:"vision"`
			} `json:"capabilities"`
		} `json:"models"`
	}
	if err := h.read(ctx, call{method: http.MethodGet, address: h.root() + "/api/v1/models"}, &got); err != nil {
		return nil, err
	}
	out := make(map[string]detail, len(got.Models))
	for _, m := range got.Models {
		d := detail{Window: m.Most}
		if len(m.Loaded) > 0 {
			d.Window = cmp.Or(m.Loaded[0].Config.Window, m.Most)
		}
		if m.Can != nil {
			d.Sees = &m.Can.Vision
		}
		out[m.Key] = d
	}
	return out, nil
}

func llamaCppTells(ctx context.Context, h *HTTP, _ []string) (map[string]detail, error) {
	var got struct {
		Data []struct {
			ID   string `json:"id"`
			Meta struct {
				Window  int `json:"n_ctx"`
				Trained int `json:"n_ctx_train"`
			} `json:"meta"`
		} `json:"data"`
	}
	if err := h.read(ctx, call{method: http.MethodGet, address: h.lists + openAIModels}, &got); err != nil {
		return nil, err
	}
	out := make(map[string]detail, len(got.Data))
	for _, m := range got.Data {
		out[m.ID] = detail{Window: cmp.Or(m.Meta.Window, m.Meta.Trained)}
	}
	return out, nil
}

func liteLLMTells(ctx context.Context, h *HTTP, _ []string) (map[string]detail, error) {
	var got struct {
		Data []struct {
			Name string `json:"model_name"`
			Info struct {
				Window int      `json:"max_input_tokens"`
				Max    int      `json:"max_output_tokens"`
				Input  *float64 `json:"input_cost_per_token"`
				Output *float64 `json:"output_cost_per_token"`
				Vision *bool    `json:"supports_vision"`
			} `json:"model_info"`
		} `json:"data"`
	}
	if err := h.read(ctx, call{method: http.MethodGet, address: h.root() + "/model/info"}, &got); err != nil {
		return nil, err
	}
	const million = 1_000_000
	out := make(map[string]detail, len(got.Data))
	for _, m := range got.Data {
		d := detail{Window: m.Info.Window, MaxOutput: m.Info.Max, Sees: m.Info.Vision}
		if in, answer := m.Info.Input, m.Info.Output; in != nil && answer != nil {
			d.Price = &config.LauncherAIModelPrice{Input: *in * million, Output: *answer * million}
		}
		out[m.Name] = d
	}
	return out, nil
}

func omlxTells(ctx context.Context, h *HTTP, _ []string) (map[string]detail, error) {
	var got struct {
		Models []struct {
			ID     string `json:"id"`
			Window int    `json:"max_context_window"`
			Max    int    `json:"max_tokens"`
		} `json:"models"`
	}
	if err := h.read(ctx, call{method: http.MethodGet, address: h.base + "/models/status"}, &got); err != nil {
		return nil, err
	}
	out := make(map[string]detail, len(got.Models))
	for _, m := range got.Models {
		out[m.ID] = detail{Window: m.Window, MaxOutput: m.Max}
	}
	return out, nil
}
