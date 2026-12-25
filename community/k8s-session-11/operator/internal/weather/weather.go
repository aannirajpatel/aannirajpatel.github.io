// Package weather asks a public weather service for the current weather in a city.
// It knows nothing about Kubernetes.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrCityNotFound means the provider does not know the city.
var ErrCityNotFound = errors.New("city not found")

// Current is the weather right now.
type Current struct {
	Celsius     float64
	Description string
}

// Temperature in both units, for example "10.1 C (50.2 F)".
func (c Current) Temperature() string {
	return fmt.Sprintf("%.1f C (%.1f F)", c.Celsius, c.Celsius*9/5+32)
}

// Provider is anything that can tell us the weather.
type Provider interface {
	Name() string
	Current(ctx context.Context, city string) (Current, error)
}

// New picks OpenWeatherMap when there is an API key, and Open-Meteo (no key needed) when there is not.
func New(apiKey string) Provider {
	if apiKey = strings.TrimSpace(apiKey); apiKey != "" {
		return &OpenWeatherMap{BaseURL: "https://api.openweathermap.org", APIKey: apiKey}
	}
	return &OpenMeteo{GeocodingURL: "https://geocoding-api.open-meteo.com", ForecastURL: "https://api.open-meteo.com"}
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

// getJSON fetches base+path?query, decodes the JSON body into out and returns the HTTP status code.
func getJSON(ctx context.Context, base, path string, query url.Values, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+query.Encode(), nil)
	if err != nil {
		return 0, errors.New("could not build the request")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		// Go puts the full URL in this error, and for OpenWeatherMap the URL contains the API key.
		// Keep only the cause, so the key never reaches a log or a status.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return 0, fmt.Errorf("could not reach %s: %w", req.URL.Host, err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("%s answered HTTP %d with something that is not JSON", req.URL.Host, resp.StatusCode)
	}
	return resp.StatusCode, nil
}
