package httpx_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"

	"github.com/parsoFish/arrkit/httpx"
	"github.com/parsoFish/arrkit/radarr"
)

// Example_unauthorized tells a rejected API key apart from every other
// failure with one errors.Is check. The service packages' own auth errors
// (qbittorrent.ErrInvalidCredentials, qbittorrent.ErrBanned,
// tautulli.ErrInvalidAPIKey) match httpx.ErrUnauthorized too.
func Example_unauthorized() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c, err := radarr.New(srv.URL, "stale-api-key")
	if err != nil {
		log.Fatal(err)
	}
	_, err = c.Health(context.Background())
	switch {
	case errors.Is(err, httpx.ErrUnauthorized):
		fmt.Println("Radarr rejected the API key")
	case err != nil:
		fmt.Println("some other failure")
	}
	// Output: Radarr rejected the API key
}
