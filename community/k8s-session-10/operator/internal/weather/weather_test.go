package weather

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeServer answers each path with a fixed status and body, and remembers the last query.
func fakeServer(t *testing.T, code int, bodies map[string]string) (*httptest.Server, map[string]string) {
	t.Helper()
	seen := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := bodies[r.URL.Path]
		if !ok {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		for k := range r.URL.Query() {
			seen[k] = r.URL.Query().Get(k)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s, seen
}

func TestNewPicksProvider(t *testing.T) {
	for key, want := range map[string]string{"": "Open-Meteo", " \n": "Open-Meteo", "abc\n": "OpenWeatherMap"} {
		if got := New(key).Name(); got != want {
			t.Errorf("New(%q) = %s, want %s", key, got, want)
		}
	}
	if got := New("abc\n").(*OpenWeatherMap).APIKey; got != "abc" {
		t.Errorf("key not trimmed: %q", got)
	}
}

func TestTemperature(t *testing.T) {
	if got := (Current{Celsius: 10.1}).Temperature(); got != "10.1 C (50.2 F)" {
		t.Error(got)
	}
}

func TestOpenMeteo(t *testing.T) {
	s, seen := fakeServer(t, 200, map[string]string{
		"/v1/search":   `{"results":[{"name":"Chapel Hill","latitude":35.9132,"longitude":-79.05584}]}`,
		"/v1/forecast": `{"current":{"time":"2026-12-25T03:45","temperature_2m":10.1,"weather_code":51}}`,
	})
	got, err := (&OpenMeteo{s.URL, s.URL}).Current(context.Background(), "Chapel Hill")
	if err != nil || got != (Current{10.1, "light drizzle"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if seen["name"] != "Chapel Hill" || seen["latitude"] != "35.9132" || seen["longitude"] != "-79.05584" {
		t.Errorf("wrong query: %v", seen)
	}
}

func TestOpenMeteoCityNotFound(t *testing.T) {
	s, _ := fakeServer(t, 200, map[string]string{"/v1/search": `{"generationtime_ms":0.5}`})
	if _, err := (&OpenMeteo{s.URL, s.URL}).Current(context.Background(), "Nowhereville"); !errors.Is(err, ErrCityNotFound) {
		t.Fatal(err)
	}
}

// The body has the shape documented at https://openweathermap.org/current
const owmBody = `{"coord":{"lon":-79.06,"lat":35.91},
"weather":[{"id":501,"main":"Rain","description":"moderate rain","icon":"10d"}],"base":"stations",
"main":{"temp":12.5,"feels_like":11.9,"temp_min":11.0,"temp_max":14.1,"pressure":1021,"humidity":60},
"visibility":10000,"wind":{"speed":4.09,"deg":121},"rain":{"1h":2.73},"clouds":{"all":83},
"dt":1726660758,"sys":{"country":"US"},"timezone":-18000,"id":4460162,"name":"Chapel Hill","cod":200}`

func TestOpenWeatherMap(t *testing.T) {
	s, seen := fakeServer(t, 200, map[string]string{"/data/2.5/weather": owmBody})
	got, err := (&OpenWeatherMap{s.URL, "k"}).Current(context.Background(), "Chapel Hill")
	if err != nil || got != (Current{12.5, "moderate rain"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if seen["q"] != "Chapel Hill" || seen["units"] != "metric" || seen["appid"] != "k" {
		t.Errorf("wrong query: %v", seen)
	}
}

func TestOpenWeatherMapErrors(t *testing.T) {
	// "cod" is a number in some error answers and a string in others.
	for code, tc := range map[int]struct{ body, want string }{
		401: {`{"cod":401,"message":"Invalid API key."}`, "rejected the API key"},
		404: {`{"cod":"404","message":"city not found"}`, ErrCityNotFound.Error()},
		429: {`{"cod":429,"message":"limit reached"}`, "HTTP 429: limit reached"},
		200: {`{}`, "without weather"},
		502: {`<html>`, "not JSON"},
	} {
		s, _ := fakeServer(t, code, map[string]string{"/data/2.5/weather": tc.body})
		_, err := (&OpenWeatherMap{s.URL, "k"}).Current(context.Background(), "x")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("HTTP %d: got %v, want %q", code, err, tc.want)
		}
	}
}

func TestAPIKeyNeverInErrors(t *testing.T) {
	s := httptest.NewServer(nil)
	s.Close() // nothing listens here any more
	_, err := (&OpenWeatherMap{s.URL, "super-secret"}).Current(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), "super-secret") {
		t.Fatalf("bad error: %v", err)
	}
}
