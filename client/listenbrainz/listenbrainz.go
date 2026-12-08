package listenbrainz

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const baseURL = "https://api.listenbrainz.org/1"

// ErrUserNotFound is returned when the user doesn't exist on ListenBrainz
var ErrUserNotFound = errors.New("user not found on ListenBrainz")

// ErrNoStatistics is returned when ListenBrainz hasn't calculated statistics for the user and range yet
var ErrNoStatistics = errors.New("ListenBrainz has no statistics for this user and time range yet")

// Client contains everything needed for a ListenBrainz client
type Client struct {
	client *http.Client
}

// New initializes a new ListenBrainz client
func New(c *http.Client) *Client {
	return &Client{client: c}
}

// TopArtist is an artist and it's main genre
type TopArtist struct {
	Name      string `json:"name"`
	Playcount int    `json:"playcount"`
	Mbid      string `json:"mbid"`
	URL       string `json:"url"`
	Genre     string `json:"genre,omitempty"`
}

func (c *Client) get(path string, q url.Values, v interface{}) (int, error) {
	req, err := http.NewRequest("GET", baseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "paste-my-taste (https://pastemytaste.site)")
	resp, err := c.client.Do(req)
	// A kept-alive connection that ListenBrainz already closed fails with "connection reset by peer", and Go
	// doesn't retry once part of the request was written. These are GETs, so try once more, except after a
	// timeout, which would only make the user wait twice as long.
	var uerr *url.Error
	if errors.As(err, &uerr) && !uerr.Timeout() {
		resp, err = c.client.Do(req)
	}
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("ListenBrainz returned status %d for %s", resp.StatusCode, path)
	}
	return resp.StatusCode, json.NewDecoder(resp.Body).Decode(v)
}

// GetTopArtists gets the top artists of a user for a range such as "this_month" or "all_time"
func (c *Client) GetTopArtists(username string, rng string, limit int) ([]TopArtist, error) {
	var res struct {
		Payload struct {
			Artists []struct {
				Mbid        string `json:"artist_mbid"`
				Name        string `json:"artist_name"`
				ListenCount int    `json:"listen_count"`
			} `json:"artists"`
		} `json:"payload"`
	}
	q := url.Values{"range": {rng}, "count": {fmt.Sprint(limit)}}
	code, err := c.get("/stats/user/"+url.PathEscape(username)+"/artists", q, &res)
	switch code {
	case http.StatusNotFound:
		return nil, ErrUserNotFound
	case http.StatusNoContent:
		return nil, ErrNoStatistics
	}
	if err != nil {
		return nil, err
	}

	var tal []TopArtist
	for _, a := range res.Payload.Artists {
		ta := TopArtist{Name: a.Name, Playcount: a.ListenCount, Mbid: a.Mbid}
		if a.Mbid != "" {
			ta.URL = "https://listenbrainz.org/artist/" + a.Mbid + "/"
		}
		tal = append(tal, ta)
	}
	return tal, nil
}

// GetGenres returns the most-voted MusicBrainz genre for each of the given artist MBIDs. Artists without a genre are
// left out of the result.
func (c *Client) GetGenres(mbids []string) (map[string]string, error) {
	var res []struct {
		Mbid string `json:"artist_mbid"`
		Tag  struct {
			Artist []struct {
				Tag       string `json:"tag"`
				Count     int    `json:"count"`
				GenreMbid string `json:"genre_mbid"`
			} `json:"artist"`
		} `json:"tag"`
	}
	q := url.Values{"artist_mbids": {strings.Join(mbids, ",")}, "inc": {"tag"}}
	if _, err := c.get("/metadata/artist/", q, &res); err != nil {
		return nil, err
	}

	genres := make(map[string]string)
	for _, a := range res {
		best := 0
		for _, t := range a.Tag.Artist {
			// Only tags linked to a MusicBrainz genre are genres, others are free-form like "seen live"
			if t.GenreMbid != "" && t.Count > best {
				best = t.Count
				genres[a.Mbid] = t.Tag
			}
		}
	}
	return genres, nil
}
