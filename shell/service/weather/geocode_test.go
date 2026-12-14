package weather

import (
	"context"
	"errors"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestGeocodeIsTheFirstPlaceOfThatName(t *testing.T) {
	var seen atomic.Value
	body := `{"results":[{"id":2950159,"name":"Berlin","latitude":52.52437,"longitude":13.41053,"country":"Deutschland","admin1":"Land Berlin","timezone":"Europe/Berlin"}],"generationtime_ms":0.9}`
	place, err := At(serveJSON(t, 200, body, &seen)).Geocode(context.Background(), " berlin ", "de")
	if err != nil {
		t.Fatal(err)
	}
	if place.Name() != "Berlin, Deutschland" || place.Coordinates().Latitude() != 52.52437 || place.Coordinates().Longitude() != 13.41053 {
		t.Errorf("place %q at %v", place.Name(), place.Coordinates())
	}
	u, err := url.Parse(seen.Load().(string))
	if err != nil {
		t.Fatal(err)
	}
	if q := u.Query(); q.Get("name") != "berlin" || q.Get("count") != "1" || q.Get("language") != "de" || q.Get("format") != "json" {
		t.Errorf("asked %s", u.RawQuery)
	}
}

func TestANameNoPlaceHasIsNotFound(t *testing.T) {
	for _, body := range []string{`{"generationtime_ms":0.5}`, `{"results":[]}`} {
		if _, err := At(serveJSON(t, 200, body, nil)).Geocode(context.Background(), "qwxz", ""); !errors.Is(err, ErrPlaceNotFound) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestAGeocoderFailureIsTheProvidersError(t *testing.T) {
	_, err := At(serveJSON(t, 400, `{"error":true,"reason":"Parameter count must be between 1 and 100."}`, nil)).Geocode(context.Background(), "x", "")
	var e *Error
	if !errors.As(err, &e) || e.Status != 400 || e.Provider != geocodingProvider {
		t.Errorf("err %v", err)
	}
	_, err = At(serveJSON(t, 200, `{"results":[{"name":"Nowhere","latitude":123,"longitude":0}]}`, nil)).Geocode(context.Background(), "x", "")
	if !errors.As(err, &e) || errors.Is(err, ErrPlaceNotFound) {
		t.Errorf("coordinates off the globe: %v", err)
	}
}
