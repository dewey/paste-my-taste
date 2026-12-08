package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/dewey/paste-my-taste/client/listenbrainz"
	"github.com/dewey/paste-my-taste/web"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// periods are the statistics ranges ListenBrainz supports, in the order they're offered
var periods = []struct{ Value, Label string }{
	{"this_week", "This week"},
	{"week", "Last week"},
	{"this_month", "This month"},
	{"month", "Last month"},
	{"quarter", "Last quarter"},
	{"half_yearly", "Last half year"},
	{"this_year", "This year"},
	{"year", "Last year"},
	{"all_time", "All time"},
}

var limits = []int{10, 15, 20, 25}

var indexTmpl = template.Must(template.New("index").Parse(web.IndexHTML))

// NewHandler returns the handler for the whole site
func NewHandler(s *service) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.Handle("GET /", http.FileServerFS(web.Public))
	mux.HandleFunc("GET /{$}", index(s))
	mux.Handle("GET /api/listenbrainz/{username}", promhttp.InstrumentHandlerCounter(
		promauto.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "pmt",
				Subsystem: "api_listenbrainz",
				Name:      "username_reqs_total",
				Help:      "Total number of requests by HTTP code",
			},
			[]string{"code", "method"},
		),
		getTaste(s),
	))
	return mux
}

// options reads the period and number of artists from the query, with defaults for missing ones
func options(q url.Values) (period string, limit int, err error) {
	period = q.Get("period")
	if period == "" {
		period = "this_month"
	}
	valid := false
	for _, p := range periods {
		valid = valid || p.Value == period
	}
	if !valid {
		return "", 0, errors.New("unsupported period")
	}
	limit = 15
	if q.Get("limit") != "" {
		if limit, err = strconv.Atoi(q.Get("limit")); err != nil {
			return "", 0, errors.New("limit has to be an integer")
		}
	}
	return period, limit, nil
}

// parseUsername accepts a username or a profile link like https://listenbrainz.org/user/deweynaut/
func parseUsername(s string) string {
	s = strings.TrimSpace(s)
	const prefix = "listenbrainz.org/user/"
	if i := strings.Index(s, prefix); i >= 0 {
		s = s[i+len(prefix):]
		if j := strings.IndexAny(s, "/?#"); j >= 0 {
			s = s[:j]
		}
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
	}
	return s
}

// errorMessage explains a failed lookup to the person who made it
func errorMessage(err error, username string) string {
	switch {
	case errors.Is(err, listenbrainz.ErrUserNotFound):
		return fmt.Sprintf("There's no ListenBrainz user called %q. Check the spelling, or paste your profile link, like https://listenbrainz.org/user/yourname/.", username)
	case errors.Is(err, listenbrainz.ErrNoStatistics):
		return fmt.Sprintf("ListenBrainz hasn't calculated statistics for %s for this period yet. Try \"Last year\" or \"All time\".", username)
	case errors.Is(err, errNotEnoughData):
		return fmt.Sprintf("%s hasn't listened to enough artists in this period yet. Try a longer one.", username)
	case errors.Is(err, errUnavailable):
		return "ListenBrainz couldn't be reached right now. Please try again in a minute."
	}
	return err.Error()
}

// joinList joins items as "a, b and c."
func joinList(items []string) string {
	if len(items) < 3 {
		return strings.Join(items, " and ")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1] + "."
}

// index renders the page, and the taste of the user when the form was submitted
func index(s *service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		data := struct {
			Username, Period, Error, Genres, Artists string
			Limit                                    int
			Links                                    bool
			Periods                                  any
			Limits                                   []int
		}{
			Username: parseUsername(q.Get("username")),
			Links:    q.Get("links") != "",
			Periods:  periods,
			Limits:   limits,
		}
		period, limit, err := options(q)
		data.Period, data.Limit = period, limit
		if err != nil {
			data.Error = err.Error()
		} else if data.Username != "" {
			al, err := s.GenerateTaste(data.Username, period, limit)
			if err != nil {
				data.Error = errorMessage(err, data.Username)
			}
			var artists, genres []string
			for _, a := range al {
				if data.Links && a.URL != "" {
					artists = append(artists, "["+a.Name+"]("+a.URL+")")
				} else {
					artists = append(artists, a.Name)
				}
				if a.Genre != "" {
					genres = append(genres, a.Genre)
				}
			}
			data.Artists, data.Genres = joinList(artists), strings.Join(genres, ", ")
		}
		if err := indexTmpl.Execute(w, data); err != nil {
			s.l.Error("failed to render page", "err", err)
		}
	}
}

// getTaste returns the generated taste from ListenBrainz for a user as JSON
func getTaste(s *service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		period, limit, err := options(r.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		al, err := s.GenerateTaste(r.PathValue("username"), period, limit)
		if errors.Is(err, listenbrainz.ErrUserNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(al)
	}
}
