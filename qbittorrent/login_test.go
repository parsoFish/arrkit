package qbittorrent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/parsoFish/arrkit/httpx"
)

// loginServer answers /auth/login with a fixed status and body and counts
// the requests it sees; /app/version answers 200 to anyone.
type loginServer struct {
	status int
	body   string
	hold   chan struct{} // when set, login waits until it is closed
	held   chan struct{} // closed when a login request is being held

	logins   atomic.Int64
	versions atomic.Int64
	referer  atomic.Value
}

func (s *loginServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.referer.Store(r.Header.Get("Referer"))
	switch r.URL.Path {
	case "/api/v2/auth/login":
		s.logins.Add(1)
		if s.hold != nil {
			close(s.held)
			<-s.hold
		}
		if s.status == http.StatusOK && s.body == "Ok." {
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "abc", Path: "/"})
		}
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(s.body))
	case "/api/v2/app/version":
		s.versions.Add(1)
		_, _ = w.Write([]byte("v5.2.3"))
	default:
		http.NotFound(w, r)
	}
}

func newLoginClient(t *testing.T, s *loginServer, user, pass string) *HTTPClient {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, user, pass)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoginOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error // nil means success; errOther means "an error that is neither"
	}{
		{"ok", http.StatusOK, "Ok.", nil},
		{"fails body", http.StatusOK, "Fails.", ErrInvalidCredentials},
		{"401", http.StatusUnauthorized, "", ErrInvalidCredentials},
		{"403 banned", http.StatusForbidden, "Your IP address has been banned", ErrBanned},
		{"500", http.StatusInternalServerError, "boom", errOther},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newLoginClient(t, &loginServer{status: tc.status, body: tc.body}, "admin", "s3cr3t-pw")
			err := c.Login(context.Background())
			switch tc.want {
			case nil:
				if err != nil {
					t.Fatalf("Login = %v, want nil", err)
				}
			case errOther:
				if err == nil || errors.Is(err, ErrInvalidCredentials) || errors.Is(err, ErrBanned) {
					t.Fatalf("Login = %v, want an error that is neither sentinel", err)
				}
			default:
				if !errors.Is(err, tc.want) {
					t.Fatalf("Login = %v, want %v", err, tc.want)
				}
				if !errors.Is(err, httpx.ErrUnauthorized) {
					t.Fatalf("%v does not match httpx.ErrUnauthorized", err)
				}
			}
			if err != nil && strings.Contains(err.Error(), "s3cr3t-pw") {
				t.Fatalf("error leaked the password: %v", err)
			}
		})
	}
}

var errOther = errors.New("any other error")

func TestLoginForcesFreshLogin(t *testing.T) {
	s := &loginServer{status: http.StatusOK, body: "Ok."}
	c := newLoginClient(t, s, "admin", "pw")
	for range 2 {
		if err := c.Login(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.logins.Load(); got != 2 {
		t.Fatalf("login requests = %d, want 2 (Login verifies every time)", got)
	}
}

func TestFailedLoginIsCachedFor30s(t *testing.T) {
	s := &loginServer{status: http.StatusOK, body: "Fails."}
	c := newLoginClient(t, s, "admin", "wrong")
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	if err := c.Login(ctx); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("first Login = %v", err)
	}
	now = now.Add(29 * time.Second)
	if err := c.Login(ctx); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("cached Login = %v", err)
	}
	if _, err := c.Version(ctx); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("cached Version = %v", err)
	}
	if got := s.logins.Load(); got != 1 {
		t.Fatalf("login requests within 30s = %d, want 1", got)
	}
	if got := s.versions.Load(); got != 0 {
		t.Fatalf("version requests = %d, want 0", got)
	}
	now = now.Add(2 * time.Second)
	if err := c.Login(ctx); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login after the cache = %v", err)
	}
	if got := s.logins.Load(); got != 2 {
		t.Fatalf("login requests after 31s = %d, want 2", got)
	}
}

func TestBannedLoginIsCachedToo(t *testing.T) {
	s := &loginServer{status: http.StatusForbidden, body: "banned"}
	c := newLoginClient(t, s, "admin", "wrong")
	for range 3 {
		if err := c.Login(context.Background()); !errors.Is(err, ErrBanned) {
			t.Fatalf("Login = %v, want ErrBanned", err)
		}
	}
	if got := s.logins.Load(); got != 1 {
		t.Fatalf("login requests = %d, want 1", got)
	}
}

func TestLoginWaitRespectsContext(t *testing.T) {
	s := &loginServer{status: http.StatusOK, body: "Ok.", hold: make(chan struct{}), held: make(chan struct{})}
	c := newLoginClient(t, s, "admin", "pw")

	var wg sync.WaitGroup
	wg.Go(func() {
		if err := c.Login(context.Background()); err != nil {
			t.Errorf("holding Login: %v", err)
		}
	})
	<-s.held

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := c.Login(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting Login = %v, want context.Canceled", err)
	}
	if _, err := c.Version(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting Version = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("a cancelled caller waited for the lock")
	}
	close(s.hold)
	wg.Wait()
}

func TestRefererIsSchemeAndHostOnly(t *testing.T) {
	s := &loginServer{status: http.StatusOK, body: "Ok."}
	srv := httptest.NewServer(s)
	defer srv.Close()
	base := strings.Replace(srv.URL, "http://", "http://u:s3cr3t-pw@", 1)
	c, err := New(base, "admin", "pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := srv.URL + "/"
	if got, _ := s.referer.Load().(string); got != want {
		t.Fatalf("Referer = %q, want %q", got, want)
	}
}

func TestRefererFor(t *testing.T) {
	cases := map[string]string{
		"http://nas:8080":                "http://nas:8080/",
		"http://u:s3cr3t-pw@nas:8080/qb": "http://nas:8080/",
		"https://[::1]:8080/a?b=c#d":     "https://[::1]:8080/",
		"nas:8080":                       "",
		"://bad":                         "",
	}
	for in, want := range cases {
		if got := refererFor(in); got != want {
			t.Errorf("refererFor(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoginWithoutCredentialsIsNoop(t *testing.T) {
	s := &loginServer{status: http.StatusOK, body: "Ok."}
	c := newLoginClient(t, s, "", "")
	if err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.logins.Load(); got != 0 {
		t.Fatalf("login requests = %d, want 0 (whitelist mode)", got)
	}
}

func TestFakeLogin(t *testing.T) {
	f := &Fake{LoginErr: ErrInvalidCredentials}
	var a Authenticator = f
	if err := a.Login(context.Background()); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Fake.Login = %v", err)
	}
	if len(f.Calls) != 1 || f.Calls[0] != "Login()" {
		t.Fatalf("Calls = %v", f.Calls)
	}
}
