package api

import (
	"errors"
	"log/slog"
	"time"

	"github.com/dewey/paste-my-taste/client/listenbrainz"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/dewey/paste-my-taste/config"
	"github.com/dewey/paste-my-taste/store"
)

type service struct {
	l                 *slog.Logger
	cfg               config.Config
	storageRepository store.StorageRepository
	client            *listenbrainz.Client
}

// NewService initializes a new generation service
func NewService(l *slog.Logger, cfg config.Config, c *listenbrainz.Client, sr store.StorageRepository) *service {
	return &service{
		l:                 l,
		cfg:               cfg,
		client:            c,
		storageRepository: sr,
	}
}

func init() {
	prometheus.MustRegister(fetchDurationHistogram, cacheHitTotalCounter, cacheRequestTotalCounter, cacheMissTotalCounter)
}

var fetchDurationHistogram = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "pmt",
		Subsystem: "fetch",
		Name:      "fetch_duration_seconds",
		Help:      "Time to fetch data from the ListenBrainz API.",
		Buckets:   []float64{5, 10, 20, 60, 120},
	},
	[]string{"period", "task"},
)

var cacheHitTotalCounter = prometheus.NewCounter(
	prometheus.CounterOpts{
		Namespace: "pmt",
		Subsystem: "cache",
		Name:      "hit_total",
		Help:      "Cache hits on the k/v store",
	},
)

var cacheMissTotalCounter = prometheus.NewCounter(
	prometheus.CounterOpts{
		Namespace: "pmt",
		Subsystem: "cache",
		Name:      "miss_total",
		Help:      "Cache misses on the k/v store",
	},
)

var cacheRequestTotalCounter = prometheus.NewCounter(
	prometheus.CounterOpts{
		Namespace: "pmt",
		Subsystem: "cache",
		Name:      "reqs_total",
		Help:      "Number of requests on the k/v store",
	},
)

var tasteGenerateOps = promauto.NewCounter(prometheus.CounterOpts{
	Namespace: "pmt",
	Subsystem: "generate",
	Name:      "taste_generate_ops_total",
	Help:      "The total number of generated tastes",
})

var tasteGenerateDuration = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "pmt",
		Subsystem: "generate",
		Name:      "taste_generate_duration_seconds",
		Help:      "Time to generate the full taste.",
		Buckets:   []float64{5, 10, 20, 60, 120},
	},
	[]string{"period"},
)

// errNotEnoughData is returned when a user has listened to fewer than three artists in the period
var errNotEnoughData = errors.New("not enough listening data available")

// errUnavailable is returned when ListenBrainz couldn't be reached or answered with an error
var errUnavailable = errors.New("error getting top artists from ListenBrainz")

// genreCacheKey is the storage key for an artist's genre. It's prefixed because the store still holds Last.FM tags keyed by MBID.
func genreCacheKey(mbid string) string {
	return "lb-genre-" + mbid
}

// GenerateTaste returns the top artists of a user, with the genre of the first few artists
func (s *service) GenerateTaste(username string, rng string, limit int) ([]listenbrainz.TopArtist, error) {
	start := time.Now()
	tal, err := s.client.GetTopArtists(username, rng, limit)
	if err != nil {
		s.l.Error("failed to get top artists", "err", err, "username", username)
		if errors.Is(err, listenbrainz.ErrUserNotFound) || errors.Is(err, listenbrainz.ErrNoStatistics) {
			return nil, err
		}
		return nil, errUnavailable
	}
	fetchDurationHistogram.WithLabelValues(rng, "get_top_artists").Observe(time.Since(start).Seconds())
	if len(tal) < 3 {
		return nil, errNotEnoughData
	}

	// We only look up genres for the top 5 artists with an MBID, from our cache if possible
	genres := make(map[string]string)
	var missing []string
	for i, ta := range tal {
		if i >= 5 || ta.Mbid == "" {
			continue
		}
		cacheRequestTotalCounter.Add(1)
		if g, err := s.storageRepository.Get(genreCacheKey(ta.Mbid)); err == nil {
			cacheHitTotalCounter.Add(1)
			genres[ta.Mbid] = g
			continue
		}
		cacheMissTotalCounter.Add(1)
		missing = append(missing, ta.Mbid)
	}
	if len(missing) > 0 {
		tagStart := time.Now()
		fetched, err := s.client.GetGenres(missing)
		fetchDurationHistogram.WithLabelValues(rng, "get_genres").Observe(time.Since(tagStart).Seconds())
		if err != nil {
			// Genres are optional, we still return the artists without them
			s.l.Error("failed to get genres", "err", err)
		}
		for mbid, g := range fetched {
			genres[mbid] = g
			// We store the newly fetched information in our storage backend so we don't have to fetch it again for the next user
			if err := s.storageRepository.Save(genreCacheKey(mbid), g); err != nil {
				s.l.Error("failed to save artist key", "err", err, "backend", s.cfg.StorageBackend)
			}
		}
	}

	// Each genre is only listed once, on the first artist that has it
	seen := make(map[string]struct{})
	for i := range tal {
		g := genres[tal[i].Mbid]
		if g == "" {
			continue
		}
		if _, ok := seen[g]; !ok {
			tal[i].Genre = g
			seen[g] = struct{}{}
		}
	}

	tasteGenerateDuration.WithLabelValues(rng).Observe(time.Since(start).Seconds())
	tasteGenerateOps.Inc()
	return tal, nil
}
