package weather

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Providers is where forecasts are fetched: each provider's endpoint,
// and the client every request goes through.
type Providers struct {
	openMeteo, visualCrossing, weatherAPI string
	client                                *http.Client
}

// Public is the providers' own endpoints.
func Public() *Providers {
	return &Providers{
		openMeteo:      "https://api.open-meteo.com/v1/forecast",
		visualCrossing: "https://weather.visualcrossing.com/VisualCrossingWebServices/rest/services/timeline",
		weatherAPI:     "https://api.weatherapi.com/v1/forecast.json",
		client:         newClient(),
	}
}

// At is every provider served from base, a stand-in server.
func At(base string) *Providers {
	return &Providers{openMeteo: base, visualCrossing: base, weatherAPI: base, client: newClient()}
}

func newClient() *http.Client { return &http.Client{Timeout: 15 * time.Second} }

// getJSON GETs endpoint?query and decodes the reply into into. auth
// marks providers whose 401/403 means a bad key (Visual Crossing and
// WeatherAPI): those report ErrAPIKeyMissing. 429 is a rate limit, any
// other non-2xx a status error.
func (p *Providers) getJSON(ctx context.Context, provider, endpoint string, query url.Values, auth bool, into any) error {
	u := endpoint
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return httpError(provider, err)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return httpError(provider, err)
	}
	defer resp.Body.Close()
	switch {
	case auth && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden):
		return apiKeyMissing(provider)
	case resp.StatusCode == http.StatusTooManyRequests:
		return rateLimited(provider)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return statusError(provider, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return httpError(provider, err)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return parseError(provider, err.Error())
	}
	return nil
}
