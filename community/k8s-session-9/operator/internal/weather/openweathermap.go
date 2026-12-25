package weather

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// OpenWeatherMap needs a free API key. https://openweathermap.org/current
type OpenWeatherMap struct {
	BaseURL string
	APIKey  string
}

func (o *OpenWeatherMap) Name() string { return "OpenWeatherMap" }

func (o *OpenWeatherMap) Current(ctx context.Context, city string) (Current, error) {
	var answer struct {
		Message string `json:"message"` // set when the request failed
		Weather []struct {
			Description string `json:"description"`
		} `json:"weather"`
		Main *struct {
			Temp float64 `json:"temp"`
		} `json:"main"`
	}
	query := url.Values{"q": {city}, "units": {"metric"}, "appid": {o.APIKey}}
	code, err := getJSON(ctx, o.BaseURL, "/data/2.5/weather", query, &answer)
	if err != nil {
		return Current{}, err
	}
	switch {
	case code == http.StatusNotFound:
		return Current{}, ErrCityNotFound
	case code == http.StatusUnauthorized:
		return Current{}, errors.New("OpenWeatherMap rejected the API key (new keys can take a few hours to work)")
	case code != http.StatusOK:
		return Current{}, fmt.Errorf("OpenWeatherMap answered HTTP %d: %s", code, answer.Message)
	case answer.Main == nil || len(answer.Weather) == 0:
		return Current{}, errors.New("OpenWeatherMap sent an answer without weather in it")
	}
	return Current{Celsius: answer.Main.Temp, Description: answer.Weather[0].Description}, nil
}
