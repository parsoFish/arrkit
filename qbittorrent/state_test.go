package qbittorrent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeState(t *testing.T) {
	cases := map[string]string{
		"pausedUP":     "stoppedUP",
		"pausedDL":     "stoppedDL",
		"paused":       "stopped",
		"stoppedUP":    "stoppedUP",
		"stoppedDL":    "stoppedDL",
		"uploading":    "uploading",
		"stalledDL":    "stalledDL",
		"":             "",
		"unknownThing": "unknownThing",
	}
	for in, want := range cases {
		if got := NormalizeState(in); got != want {
			t.Errorf("NormalizeState(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTorrentsNormalisesPausedStates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/torrents/info" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"hash":"h1","state":"pausedUP"},{"hash":"h2","state":"pausedDL"},{"hash":"h3","state":"uploading"}]`))
	}))
	defer srv.Close()
	c, err := New(srv.URL, "", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Torrents(context.Background(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"stoppedUP", "stoppedDL", "uploading"}
	for i, tor := range got {
		if tor.State != want[i] {
			t.Errorf("torrent %d State = %q, want %q", i, tor.State, want[i])
		}
	}
}
