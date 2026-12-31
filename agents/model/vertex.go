package model

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

const (
	vertexAnthropicVersion = "vertex-2023-10-16"
	vertexPublishers       = "/publishers/"
	vertexGoogle           = "google"
	vertexAnthropic        = "anthropic"
)

// vertexSignIn is what Vertex AI has the same for the models of everyone.
type vertexSignIn struct{}

func (vertexSignIn) authorize(r *http.Request, _ []byte, key string) error { return bearer(r, key) }

// models asks for something small, which fails without access, as there is no
// list of what a project may use, and then has what the catalogue knows.
func (vertexSignIn) models(get getter) ([]string, error) {
	if _, err := get("/endpoints?pageSize=1"); err != nil {
		return nil, err
	}
	known := catalogue.At(string(config.ProviderVertex))
	out := make([]string, len(known))
	for i, m := range known {
		out[i] = m.ID
	}
	return out, nil
}

// newVertex is how a model is asked: in the format of who made it.
func newVertex(model, origin string) wire {
	if strings.HasPrefix(model, agentsapi.ClaudeModels) {
		return vertexClaude{messages: anthropic{model: model, origin: origin + " " + vertexAnthropic}}
	}
	return vertexGemini{contents: generate{model: model, origin: origin + " " + vertexGoogle}}
}

// vertexGemini is a model of Google.
type vertexGemini struct {
	vertexSignIn
	contents generate
}

func (w vertexGemini) path() string { return vertexPublishers + vertexGoogle + w.contents.path() }

func (w vertexGemini) request(req Request) (any, error) { return w.contents.request(req) }

func (w vertexGemini) read(stream io.Reader, a *answer) (*Sent, error) {
	return w.contents.read(stream, a)
}

// vertexClaude is a model of Anthropic, whose format names neither the model nor
// takes its version in a header here.
type vertexClaude struct {
	vertexSignIn
	messages anthropic
}

func (w vertexClaude) path() string {
	return vertexPublishers + vertexAnthropic + "/" + modelsPath + url.PathEscape(w.messages.model) + ":streamRawPredict"
}

func (w vertexClaude) request(req Request) (any, error) {
	out := w.messages.asked(req)
	out.Model, out.Version = "", vertexAnthropicVersion
	return out, nil
}

func (w vertexClaude) read(stream io.Reader, a *answer) (*Sent, error) {
	return w.messages.read(stream, a)
}
