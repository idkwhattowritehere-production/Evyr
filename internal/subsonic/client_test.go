package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(srv.URL, "admin", "sesame"), srv
}

func TestPing(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/ping" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("u") != "admin" || q.Get("f") != "json" {
			t.Errorf("missing auth params: %v", q)
		}
		if len(q.Get("t")) != 32 || len(q.Get("s")) == 0 {
			t.Errorf("missing token/salt")
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	})
	if err := c.Ping(); err != nil {
		t.Fatalf("Ping() = %v", err)
	}
}

func TestPingAuthError(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	if err := c.Ping(); err == nil || !strings.Contains(err.Error(), "authentication") {
		t.Fatalf("expected auth error, got %v", err)
	}
}

func TestGetAlbumList2(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/getAlbumList2" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("type") != "newest" {
			t.Errorf("expected type=newest")
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","albumList2":{"album":[{"id":"al-1","name":"Nightdrive","artist":"Synth","artistId":"ar-1","coverArt":"al-1","songCount":10,"duration":2530,"year":2021}]}}}`))
	})
	albums, err := c.GetAlbumList2("newest", 60, 0)
	if err != nil {
		t.Fatalf("GetAlbumList2() error = %v", err)
	}
	if len(albums) != 1 || albums[0].Title != "Nightdrive" || albums[0].Year != 2021 {
		t.Fatalf("unexpected albums: %+v", albums)
	}
}

func TestGetAlbum(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","album":{"id":"al-1","name":"Nightdrive","artist":"Synth","coverArt":"al-1","songCount":2,"duration":300,"song":[{"id":"so-1","title":"Neon","duration":150,"track":1},{"id":"so-2","title":"Rain","duration":150,"track":2}]}}}`))
	})
	al, songs, err := c.GetAlbum("al-1")
	if err != nil {
		t.Fatalf("GetAlbum() error = %v", err)
	}
	if al.Title != "Nightdrive" || len(songs) != 2 || songs[1].Title != "Rain" {
		t.Fatalf("unexpected result: %+v %+v", al, songs)
	}
}

func TestStreamURL(t *testing.T) {
	c := New("http://localhost:4533", "admin", "sesame")
	u, err := c.StreamURL("so-1", 90)
	if err != nil {
		t.Fatalf("StreamURL() error = %v", err)
	}
	if !strings.Contains(u, "/rest/stream") || !strings.Contains(u, "id=so-1") {
		t.Fatalf("unexpected url %s", u)
	}
	if !strings.Contains(u, "format=mp3") || !strings.Contains(u, "timeOffset=90") {
		t.Fatalf("missing stream params: %s", u)
	}
}

func TestCoverURL(t *testing.T) {
	c := New("http://localhost:4533", "admin", "sesame")
	u, err := c.CoverURL("al-1", 300)
	if err != nil {
		t.Fatalf("CoverURL() error = %v", err)
	}
	if !strings.Contains(u, "/rest/getCoverArt") || !strings.Contains(u, "id=al-1") || !strings.Contains(u, "size=300") {
		t.Fatalf("unexpected url %s", u)
	}
}

func TestSearch3(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != "neon" {
			t.Errorf("unexpected query %q", r.URL.Query().Get("query"))
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"id":"ar-1","name":"Neon Nights"}],"album":[{"id":"al-9","name":"Neon"}],"song":[{"id":"so-9","title":"Neon Rain"}]}}}`))
	})
	artists, albums, songs, err := c.Search3("neon")
	if err != nil {
		t.Fatalf("Search3() error = %v", err)
	}
	if len(artists) != 1 || len(albums) != 1 || len(songs) != 1 {
		t.Fatalf("unexpected search results")
	}
}

func TestServerErrorPropagates(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"wrong credentials"}}}`))
	})
	if err := c.Ping(); err == nil || !strings.Contains(err.Error(), "wrong credentials") {
		t.Fatalf("expected server error, got %v", err)
	}
}

func TestTokenChangesPerRequest(t *testing.T) {
	var first, second string
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if first == "" {
			first = r.URL.Query().Get("t")
		} else {
			second = r.URL.Query().Get("t")
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	})
	_ = c.Ping()
	_ = c.Ping()
	if first == second {
		t.Fatalf("expected fresh salt per request")
	}
}

func TestStreamRange(t *testing.T) {
	var rangeHeader, path string
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		rangeHeader = r.Header.Get("Range")
		w.Header().Set("Content-Range", "bytes 1600-")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("ID3"))
	})
	rc, err := c.StreamRange("song-1", 1600)
	if err != nil {
		t.Fatalf("StreamRange() error = %v", err)
	}
	defer rc.Close()
	if path != "/rest/stream" {
		t.Fatalf("unexpected path %s", path)
	}
	if rangeHeader != "bytes=1600-" {
		t.Fatalf("unexpected Range header %q", rangeHeader)
	}
	body, err := io.ReadAll(rc)
	if err != nil || string(body) != "ID3" {
		t.Fatalf("unexpected body %q err %v", body, err)
	}
}

func TestStreamRangeRejectsFullResponse(t *testing.T) {
	c, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("full"))
	})
	rc, err := c.StreamRange("song-1", 1600)
	if err == nil {
		rc.Close()
		t.Fatal("expected error for 200 response")
	}
}
