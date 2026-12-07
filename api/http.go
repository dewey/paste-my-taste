package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/dewey/paste-my-taste/client/listenbrainz"
	"github.com/go-chi/chi"
	"github.com/go-chi/cors"
	"github.com/go-chi/render"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewHandler initializes a new router
func NewHandler(s service) *chi.Mux {
	r := chi.NewRouter()

	cors := cors.New(cors.Options{
		// AllowedOrigins: []string{"https://foo.com"}, // Use this to allow specific origin hosts
		AllowedOrigins: []string{"*"},
		// AllowOriginFunc:  func(r *http.Request, origin string) bool { return true },
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300, // Maximum value not ignored by any of major browsers
	})
	r.Use(cors.Handler)

	// Public routes
	r.Group(func(r chi.Router) {
		r.Get("/listenbrainz/{username}", promhttp.InstrumentHandlerCounter(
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
	})

	return r
}

// ranges are the statistics ranges ListenBrainz supports
var ranges = map[string]bool{
	"this_week": true, "this_month": true, "this_year": true,
	"week": true, "month": true, "quarter": true, "half_yearly": true, "year": true, "all_time": true,
}

// getTaste returns the generated taste from ListenBrainz for a user
func getTaste(s service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var username, period string
		var limit int
		username = chi.URLParam(r, "username")
		if username == "" {
			http.Error(w, "username not allowed to be empty", http.StatusBadRequest)
			return
		}
		q := r.URL.Query()
		if q.Get("period") != "" {
			period = q.Get("period")
		} else {
			period = "this_month"
		}
		if !ranges[period] {
			http.Error(w, "unsupported period", http.StatusBadRequest)
			return
		}

		if q.Get("limit") != "" {
			l, err := strconv.Atoi(q.Get("limit"))
			if err != nil {
				http.Error(w, "limit has to be an integer", http.StatusInternalServerError)
				return
			}
			limit = l
		} else {
			limit = 15
		}

		al, err := s.GenerateTaste(username, period, limit)
		if errors.Is(err, listenbrainz.ErrUserNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		render.JSON(w, r, al)
	}
}
