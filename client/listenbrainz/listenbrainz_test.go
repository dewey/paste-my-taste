package listenbrainz

import (
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
)

// failingTransport fails the first request with err and answers later ones with a top artists payload
type failingTransport struct {
	err   error
	calls int
}

func (t *failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	t.calls++
	if t.calls == 1 {
		return nil, t.err
	}
	body := `{"payload":{"artists":[{"artist_mbid":"a","artist_name":"Ye","listen_count":23}]}}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestGetTopArtistsRetriesResetConnection(t *testing.T) {
	tr := &failingTransport{err: syscall.ECONNRESET}
	artists, err := New(&http.Client{Transport: tr}).GetTopArtists("deweynaut", "this_month", 15)
	if err != nil {
		t.Fatalf("expected the retry to succeed, got %v", err)
	}
	if len(artists) != 1 || artists[0].Name != "Ye" || tr.calls != 2 {
		t.Fatalf("got %+v after %d calls, want Ye after 2 calls", artists, tr.calls)
	}
}

func TestGetTopArtistsDoesNotRetryTimeout(t *testing.T) {
	tr := &failingTransport{err: os.ErrDeadlineExceeded}
	if _, err := New(&http.Client{Transport: tr}).GetTopArtists("deweynaut", "this_month", 15); err == nil {
		t.Fatal("expected the timeout to be returned")
	}
	if tr.calls != 1 {
		t.Fatalf("got %d calls, want 1", tr.calls)
	}
}
