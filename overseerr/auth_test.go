package overseerr

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/parsoFish/arrkit/httpx"
)

func authServer(t *testing.T, status int, gotKey *string) *HTTPClient {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/auth/me" {
			http.NotFound(w, r)
			return
		}
		*gotKey = r.Header.Get("X-Api-Key")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "s3cr3t-key")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCheckAuthSendsKeyToAuthMe(t *testing.T) {
	var key string
	c := authServer(t, http.StatusOK, &key)
	if err := c.CheckAuth(context.Background()); err != nil {
		t.Fatalf("CheckAuth: %v", err)
	}
	if key != "s3cr3t-key" {
		t.Fatalf("X-Api-Key = %q", key)
	}
}

func TestCheckAuthRejectedKey(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		var key string
		err := authServer(t, status, &key).CheckAuth(context.Background())
		if !errors.Is(err, httpx.ErrUnauthorized) {
			t.Errorf("status %d: err = %v, want httpx.ErrUnauthorized", status, err)
		}
		if err != nil && strings.Contains(err.Error(), "s3cr3t-key") {
			t.Errorf("error leaked the key: %v", err)
		}
	}
}

func TestCheckAuthOtherFailureIsNotAuth(t *testing.T) {
	var key string
	err := authServer(t, http.StatusInternalServerError, &key).CheckAuth(context.Background())
	if err == nil || errors.Is(err, httpx.ErrUnauthorized) {
		t.Fatalf("err = %v, want a non-auth error", err)
	}
}

func TestCheckAuthRequiresAUser(t *testing.T) {
	for name, body := range map[string]string{
		"html login page": `<html>sign in</html>`,
		"no id":           `{}`,
		"id zero":         `{"id":0}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			c, err := New(srv.URL, "k")
			if err != nil {
				t.Fatal(err)
			}
			if err := c.CheckAuth(context.Background()); err == nil {
				t.Fatal("CheckAuth accepted a response that names no user")
			}
		})
	}
}

func TestFakeCheckAuth(t *testing.T) {
	f := &Fake{AuthErr: &httpx.APIError{Status: http.StatusUnauthorized}}
	var a AuthChecker = f
	if err := a.CheckAuth(context.Background()); !errors.Is(err, httpx.ErrUnauthorized) {
		t.Fatalf("Fake.CheckAuth = %v", err)
	}
	if len(f.Calls) != 1 || f.Calls[0] != "CheckAuth()" {
		t.Fatalf("Calls = %v", f.Calls)
	}
}
