package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrUnauthorized is matched (errors.Is) by every *APIError whose status is
// 401 or 403: the server rejected the credentials the request carried, or
// the request carried none. Service packages wrap it in their own typed
// errors (qbittorrent.ErrInvalidCredentials, tautulli.ErrInvalidAPIKey), so
// a caller can tell bad credentials from every other failure with one check.
var ErrUnauthorized = errors.New("httpx: unauthorized")

// APIError is returned for any non-2xx response.
type APIError struct {
	Status int
	Method string
	URL    string
	// Body is the response body, or a placeholder when the request carried a
	// query string. For an arr-style validation response it is reduced to
	// "propertyName: errorMessage; …" (see Validation).
	Body string
	// Validation holds an arr-style validation response
	// ([{"propertyName": …, "errorMessage": …}]), reduced to those two
	// fields. Every other field, attemptedValue in particular (it can be a
	// password), is dropped. Nil for any other body.
	Validation []ValidationError
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.URL, e.Status, truncate(e.Body, 200))
}

// Is reports whether target is ErrUnauthorized and the status is 401 or 403.
func (e *APIError) Is(target error) bool {
	return target == ErrUnauthorized &&
		(e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden)
}

// ValidationError is one entry of an arr app's validation response.
type ValidationError struct {
	PropertyName string `json:"propertyName"`
	ErrorMessage string `json:"errorMessage"`
}

// parseValidation recognises an arr validation body: a non-empty JSON array
// whose every element names a property or carries a message. Anything else
// returns false.
func parseValidation(raw []byte) ([]ValidationError, bool) {
	var entries []ValidationError
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) == 0 {
		return nil, false
	}
	for _, e := range entries {
		if e.PropertyName == "" && e.ErrorMessage == "" {
			return nil, false
		}
	}
	return entries, true
}

// renderValidation turns entries into "propertyName: errorMessage; …".
func renderValidation(entries []ValidationError) string {
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		parts = append(parts, e.PropertyName+": "+e.ErrorMessage)
	}
	return strings.Join(parts, "; ")
}
