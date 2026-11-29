package tautulli

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/parsoFish/arrkit/httpx"
)

const testKey = "s3cr3t-key"

func pingWith(t *testing.T, status int, body string) error {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, testKey)
	if err != nil {
		t.Fatal(err)
	}
	err = c.Ping(context.Background())
	if err != nil && strings.Contains(err.Error(), testKey) {
		t.Fatalf("error leaked the API key: %v", err)
	}
	return err
}

func envelopeWith(result, message string) string {
	return `{"response":{"result":"` + result + `","message":"` + message + `","data":{}}}`
}

func TestPingInvalidAPIKey(t *testing.T) {
	cases := map[string]error{
		"http 401":         pingWith(t, http.StatusUnauthorized, envelopeWith("error", "Invalid apikey")),
		"200 invalid":      pingWith(t, http.StatusOK, envelopeWith("error", "Invalid apikey")),
		"200 key required": pingWith(t, http.StatusOK, envelopeWith("error", "Parameter apikey is required")),
	}
	for name, err := range cases {
		if !errors.Is(err, ErrInvalidAPIKey) || !errors.Is(err, httpx.ErrUnauthorized) {
			t.Errorf("%s: err = %v, want ErrInvalidAPIKey matching httpx.ErrUnauthorized", name, err)
		}
	}
}

func TestPingAPIDisabled(t *testing.T) {
	err := pingWith(t, http.StatusOK, envelopeWith("error", "API not enabled"))
	if !errors.Is(err, ErrAPIDisabled) {
		t.Fatalf("err = %v, want ErrAPIDisabled", err)
	}
	if errors.Is(err, httpx.ErrUnauthorized) || errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("a disabled API is not a bad key: %v", err)
	}
}

func TestOtherErrorsAreNotAuth(t *testing.T) {
	err := pingWith(t, http.StatusOK, envelopeWith("error", "Unknown command"))
	if err == nil || errors.Is(err, ErrInvalidAPIKey) || errors.Is(err, ErrAPIDisabled) {
		t.Fatalf("err = %v, want a plain error", err)
	}
	if err := pingWith(t, http.StatusOK, envelopeWith("success", "")); err != nil {
		t.Fatalf("success: %v", err)
	}
}
