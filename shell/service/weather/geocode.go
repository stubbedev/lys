package weather

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/desktop/geo"
)

// geocodingProvider names Open-Meteo's geocoding API in errors.
const geocodingProvider = "open-meteo-geocoding"

// ErrPlaceNotFound is a place name the geocoder knows no place by.
var ErrPlaceNotFound = errors.New("weather: no place of that name")

// geocodingResponse is the geocoder's reply: no results when nothing
// matches, as it leaves empty fields out.
type geocodingResponse struct {
	Results []struct {
		Name      string  `json:"name"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Country   string  `json:"country"`
	} `json:"results"`
}

// Geocode is the place Open-Meteo's geocoder ranks first for name, in
// language (a BCP 47 tag, "" for English), named "<name>, <country>".
func (p *Providers) Geocode(ctx context.Context, name, language string) (geo.Place, error) {
	name = strings.TrimSpace(name)
	query := url.Values{"name": {name}, "count": {"1"}, "format": {"json"}}
	if language != "" {
		query.Set("language", language)
	}
	var data geocodingResponse
	if err := p.getJSON(ctx, api{provider: geocodingProvider, endpoint: p.geocoding}, query, &data); err != nil {
		return geo.Place{}, err
	}
	if len(data.Results) == 0 {
		return geo.Place{}, ErrPlaceNotFound
	}
	r := data.Results[0]
	at, err := geo.NewCoordinates(r.Latitude, r.Longitude)
	if err != nil {
		return geo.Place{}, parseError(geocodingProvider, err.Error())
	}
	shown := r.Name
	if r.Country != "" {
		shown += ", " + r.Country
	}
	return geo.NewPlace(shown, at), nil
}
