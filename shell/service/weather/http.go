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
	openMeteo, visualCrossing, weatherAPI, geocoding string
	client                                           *http.Client
}

// Public is the providers' own endpoints.
func Public() *Providers {
	return &Providers{
		openMeteo:      "https://api.open-meteo.com/v1/forecast",
		visualCrossing: "https://weather.visualcrossing.com/VisualCrossingWebServices/rest/services/timeline",
		weatherAPI:     "https://api.weatherapi.com/v1/forecast.json",
		geocoding:      "https://geocoding-api.open-meteo.com/v1/search",
		client:         newClient(),
	}
}

// At is every provider served from base, a stand-in server.
func At(base string) *Providers {
	return &Providers{openMeteo: base, visualCrossing: base, weatherAPI: base, geocoding: base, client: newClient()}
}

func newClient() *http.Client { return &http.Client{Timeout: 15 * time.Second} }

// access is how a provider's API is reached: openly, or with a key
// (Visual Crossing and WeatherAPI), whose 401/403 means a refused key.
type access uint8

const (
	openAccess access = iota
	keyedAccess
)

// api is one provider's endpoint: its name in errors, where it answers
// and how it is reached.
type api struct {
	provider string
	endpoint string
	access   access
	// exhausted tells a key without calls left from a refused one, by the
	// body of a 403; nil for an API that answers 429 to it.
	exhausted func(body []byte) bool
}

// getJSON GETs a's endpoint with query and decodes the reply into into.
// A keyed API's 401/403 reports ErrKeyRefused, or ErrQuotaUsed. 429 is a rate limit,
// any other non-2xx a status error.
func (p *Providers) getJSON(ctx context.Context, a api, query url.Values, into any) error {
	provider, u := a.provider, a.endpoint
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
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return httpError(provider, err)
	}
	switch {
	case resp.StatusCode == http.StatusForbidden && a.exhausted != nil && a.exhausted(body):
		return quotaUsed(provider)
	case a.access == keyedAccess && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden):
		return keyRefused(provider, resp.StatusCode)
	case resp.StatusCode == http.StatusTooManyRequests:
		return rateLimited(provider)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return statusError(provider, resp.StatusCode)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return parseError(provider, err.Error())
	}
	return nil
}
