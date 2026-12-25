package weather

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// OpenMeteo is free for non-commercial use and needs no key. https://open-meteo.com/en/docs
type OpenMeteo struct {
	GeocodingURL string
	ForecastURL  string
}

func (o *OpenMeteo) Name() string { return "Open-Meteo" }

// Current makes two calls: city name to coordinates, then coordinates to weather.
func (o *OpenMeteo) Current(ctx context.Context, city string) (Current, error) {
	var places struct {
		Results []struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	code, err := getJSON(ctx, o.GeocodingURL, "/v1/search", url.Values{"name": {city}, "count": {"1"}}, &places)
	if err != nil {
		return Current{}, err
	}
	if code != http.StatusOK {
		return Current{}, fmt.Errorf("Open-Meteo geocoding answered HTTP %d", code)
	}
	if len(places.Results) == 0 {
		return Current{}, ErrCityNotFound
	}

	var forecast struct {
		Reason  string `json:"reason"` // set when the request failed
		Current *struct {
			Temperature float64 `json:"temperature_2m"`
			WeatherCode int     `json:"weather_code"`
		} `json:"current"`
	}
	code, err = getJSON(ctx, o.ForecastURL, "/v1/forecast", url.Values{
		"latitude":  {fmt.Sprint(places.Results[0].Latitude)},
		"longitude": {fmt.Sprint(places.Results[0].Longitude)},
		"current":   {"temperature_2m,weather_code"},
	}, &forecast)
	if err != nil {
		return Current{}, err
	}
	if code != http.StatusOK || forecast.Current == nil {
		return Current{}, fmt.Errorf("Open-Meteo answered HTTP %d %s", code, forecast.Reason)
	}
	return Current{Celsius: forecast.Current.Temperature, Description: describe(forecast.Current.WeatherCode)}, nil
}

// describe turns a WMO weather code into words. The table is in the Open-Meteo docs.
func describe(code int) string {
	words := map[int]string{
		0: "clear sky", 1: "mainly clear", 2: "partly cloudy", 3: "overcast",
		45: "fog", 48: "freezing fog",
		51: "light drizzle", 53: "drizzle", 55: "heavy drizzle", 56: "light freezing drizzle", 57: "freezing drizzle",
		61: "light rain", 63: "rain", 65: "heavy rain", 66: "light freezing rain", 67: "freezing rain",
		71: "light snow", 73: "snow", 75: "heavy snow", 77: "snow grains",
		80: "light showers", 81: "showers", 82: "violent showers", 85: "light snow showers", 86: "snow showers",
		95: "thunderstorm", 96: "thunderstorm with hail", 99: "thunderstorm with heavy hail",
	}
	if w, ok := words[code]; ok {
		return w
	}
	return fmt.Sprintf("weather code %d", code)
}
