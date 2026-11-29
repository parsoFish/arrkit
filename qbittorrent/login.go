package qbittorrent

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/parsoFish/arrkit/httpx"
)

// failedLoginTTL is how long a rejected login is remembered. qBittorrent bans
// an IP after a few failed logins (5 by default), so a client must not keep
// retrying credentials the server has already refused.
const failedLoginTTL = 30 * time.Second

// Login outcomes. Both match httpx.ErrUnauthorized through errors.Is.
var (
	// ErrInvalidCredentials means qBittorrent rejected the username or
	// password (HTTP 200 "Fails." or HTTP 401).
	ErrInvalidCredentials = fmt.Errorf("qbittorrent: invalid credentials (username or password rejected): %w", httpx.ErrUnauthorized)
	// ErrBanned means qBittorrent answered the login with 403: it has banned
	// this client's IP after too many failed logins. The ban lifts after
	// the WebUI's ban duration or a qBittorrent restart.
	ErrBanned = fmt.Errorf("qbittorrent: IP banned after too many failed logins: %w", httpx.ErrUnauthorized)
)

// Authenticator verifies credentials. It is separate from Client so that
// existing Client implementations keep compiling.
type Authenticator interface {
	// Login logs in with the client's credentials, replacing any session.
	Login(ctx context.Context) error
}

var (
	_ Authenticator = (*HTTPClient)(nil)
	_ Authenticator = (*Fake)(nil)
)

// refererFor builds the Referer qBittorrent's CSRF check compares with its
// Host header: scheme and host only, so it never carries userinfo or a path.
// It returns "" for a URL httpx.New will reject anyway.
func refererFor(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/"
}

// lockLogin takes the login slot, or gives up when ctx ends first. Holding
// the slot guards loggedIn, session, failedErr and failedUntil.
func (c *HTTPClient) lockLogin(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case c.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *HTTPClient) unlockLogin() { <-c.sem }

// Login logs in with the client's credentials and reports whether
// qBittorrent accepted them: nil, ErrInvalidCredentials, ErrBanned, or a
// transport/HTTP error. It always sends a fresh login (it is a check, not
// "ensure a session"), except within failedLoginTTL of a rejected login,
// when it returns that rejection without contacting the server. With an
// empty username and password there is nothing to verify (the WebUI's
// subnet whitelist is in use), so Login returns nil; call Version to check
// that the whitelist admits this client.
func (c *HTTPClient) Login(ctx context.Context) error {
	if err := c.lockLogin(ctx); err != nil {
		return err
	}
	defer c.unlockLogin()
	c.loggedIn = false
	return c.login(ctx)
}

// login authenticates and stores the SID cookie in the shared cookie jar.
// The caller must hold the login slot.
func (c *HTTPClient) login(ctx context.Context) error {
	if c.user == "" && c.pass == "" {
		return nil
	}
	if c.failedErr != nil && c.now().Before(c.failedUntil) {
		return c.failedErr
	}
	var body string
	form := url.Values{"username": {c.user}, "password": {c.pass}}
	err := c.h.PostForm(ctx, apiBase+"/auth/login", form, &body)
	var rejected error
	switch {
	case httpx.IsStatus(err, http.StatusForbidden):
		rejected = ErrBanned
	case httpx.IsStatus(err, http.StatusUnauthorized):
		rejected = ErrInvalidCredentials
	case err != nil:
		return fmt.Errorf("qbittorrent login: %w", err)
	case strings.TrimSpace(body) != "Ok.":
		rejected = ErrInvalidCredentials
	}
	if rejected != nil {
		c.loggedIn = false
		c.failedErr, c.failedUntil = rejected, c.now().Add(failedLoginTTL)
		return rejected
	}
	c.loggedIn = true
	c.session++
	c.failedErr = nil
	return nil
}

// ensureSession logs in unless a session already exists, and returns the
// session generation the caller's request runs under.
func (c *HTTPClient) ensureSession(ctx context.Context) (uint64, error) {
	if err := c.lockLogin(ctx); err != nil {
		return 0, err
	}
	defer c.unlockLogin()
	if !c.loggedIn {
		if err := c.login(ctx); err != nil {
			return 0, err
		}
	}
	return c.session, nil
}

// renewSession logs in again after a request made under session generation
// `failed` got a 403. If another caller has already renewed that session, it
// does nothing.
func (c *HTTPClient) renewSession(ctx context.Context, failed uint64) error {
	if err := c.lockLogin(ctx); err != nil {
		return err
	}
	defer c.unlockLogin()
	if c.loggedIn && c.session != failed {
		return nil
	}
	c.loggedIn = false
	return c.login(ctx)
}

// withAuth runs fn, logging in first if needed and once more after a 403
// (the session expired between calls).
func (c *HTTPClient) withAuth(ctx context.Context, fn func() error) error {
	session, err := c.ensureSession(ctx)
	if err != nil {
		return err
	}
	err = fn()
	if httpx.IsStatus(err, http.StatusForbidden) {
		if lerr := c.renewSession(ctx, session); lerr != nil {
			return lerr
		}
		return fn()
	}
	return err
}
