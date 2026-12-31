package model

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/agents/model/catalogue"
	"github.com/stubbedev/lys/desktop/config"
)

const (
	azureService = "/openai"
	azureV1      = azureService + catalogue.V1
)

// azure is one of OpenAI's formats at the addresses that Azure has it.
type azure struct {
	format wire
	at     string
	// lists is where the models are listed.
	lists string
}

// newAzure is how the model of cfg, a deployment, is asked, and the address its
// paths are under. With a version that is a date the older paths are asked, in
// which Chat Completions name the deployment.
func newAzure(base string, cfg config.LauncherAIProvider, model, origin string) (azure, string) {
	root := strings.TrimSuffix(strings.TrimSuffix(base, catalogue.V1), azureService)
	dated := cfg.APIVersion != "" && cfg.APIVersion[0] >= '0' && cfg.APIVersion[0] <= '9'
	var format wire = responses{model: model, origin: origin}
	path := format.path()
	if catalogue.RouteOf(cfg, model).Wire == catalogue.WireChat {
		format = chat{model: model, origin: origin}
		path = format.path()
		if dated {
			path = "/deployments/" + url.PathEscape(model) + path
		}
	}
	query := ""
	if cfg.APIVersion != "" {
		query = "?api-version=" + url.QueryEscape(cfg.APIVersion)
	}
	under := azureV1
	if dated {
		under = azureService
	}
	return azure{format: format, at: path + query, lists: openAIModels + query}, root + under
}

func (w azure) path() string { return w.at }

func (azure) authorize(r *http.Request, _ []byte, key string) error {
	if !authorized(r) {
		addHeader(r, "api-key", key)
	}
	return nil
}

func (w azure) request(req Request) (any, error) { return w.format.request(req) }

func (w azure) read(stream io.Reader, a *answer) (*Sent, error) { return w.format.read(stream, a) }

func (w azure) models(get getter) ([]string, error) { return dataIDs(w.lists, get) }
