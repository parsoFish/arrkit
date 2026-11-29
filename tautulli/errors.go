package tautulli

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/parsoFish/arrkit/httpx"
)

var (
	// ErrInvalidAPIKey means Tautulli rejected the API key (HTTP 401, or
	// result "error" with a message about the apikey). It matches
	// httpx.ErrUnauthorized through errors.Is.
	ErrInvalidAPIKey = fmt.Errorf("tautulli: invalid API key: %w", httpx.ErrUnauthorized)
	// ErrAPIDisabled means the API is switched off in Tautulli's settings
	// (config.ini api_enabled = 0). It is not an auth failure.
	ErrAPIDisabled = errors.New("tautulli: API not enabled in Tautulli settings")
)

// classifyMessage maps an error envelope's message to a typed error, or nil
// when the message is about something else.
func classifyMessage(msg string) error {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "api not enabled"):
		return ErrAPIDisabled
	case strings.Contains(lower, "apikey"):
		return ErrInvalidAPIKey
	}
	return nil
}

// classifyHTTP maps a transport-level error to ErrInvalidAPIKey for a 401.
// httpx omits the body of that response (the request carries apikey in its
// query), so the envelope's message cannot be read.
func classifyHTTP(err error) error {
	if httpx.IsStatus(err, http.StatusUnauthorized) {
		return ErrInvalidAPIKey
	}
	return nil
}
