package api

import (
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/dewey/paste-my-taste/client/listenbrainz"
	"github.com/dewey/paste-my-taste/config"
	"github.com/dewey/paste-my-taste/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}

// fakeListenBrainz knows one user, deweynaut, and fails every request with a network error while *down is set
func fakeListenBrainz(down *bool) http.RoundTripper {
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case *down:
			return nil, errors.New("connection refused")
		case r.URL.Path == "/1/stats/user/deweynaut/artists":
			return respond(http.StatusOK, `{"payload":{"artists":[
				{"artist_name":"Ye","listen_count":23},
				{"artist_name":"Madlib","listen_count":12},
				{"artist_name":"Burial","listen_count":9}]}}`), nil
		case strings.HasPrefix(r.URL.Path, "/1/stats/user/"):
			return respond(http.StatusNotFound, `{"code":404}`), nil
		}
		return respond(http.StatusOK, `[]`), nil
	})
}

func TestIndexLookups(t *testing.T) {
	// The handler registers its metrics, so there's one for all cases
	var down bool
	mem, _ := store.NewMemRepository(30, 60)
	lb := listenbrainz.New(&http.Client{Transport: fakeListenBrainz(&down)})
	h := NewHandler(NewService(slog.New(slog.DiscardHandler), config.Config{}, lb, mem))

	for _, tc := range []struct {
		name, username string
		down           bool
		want           string
	}{
		{"profile link", "https://listenbrainz.org/user/deweynaut/", false, "Ye, Madlib and Burial."},
		{"profile link without scheme", "listenbrainz.org/user/deweynaut/stats/", false, "Ye, Madlib and Burial."},
		{"unknown user", "nobody", false, `There's no ListenBrainz user called "nobody".`},
		{"unknown user from link", "https://listenbrainz.org/user/nobody", false, `There's no ListenBrainz user called "nobody".`},
		{"ListenBrainz down", "deweynaut", true, "ListenBrainz couldn't be reached right now."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			down = tc.down
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/?username="+url.QueryEscape(tc.username), nil))
			if body := html.UnescapeString(rec.Body.String()); !strings.Contains(body, tc.want) {
				t.Fatalf("page doesn't contain %q:\n%s", tc.want, body)
			}
		})
	}
}
