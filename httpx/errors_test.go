package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIErrorIsUnauthorizedFor401And403(t *testing.T) {
	cases := map[int]bool{
		http.StatusUnauthorized:        true,
		http.StatusForbidden:           true,
		http.StatusBadRequest:          false,
		http.StatusNotFound:            false,
		http.StatusInternalServerError: false,
	}
	for status, want := range cases {
		err := error(&APIError{Status: status})
		if got := errors.Is(err, ErrUnauthorized); got != want {
			t.Errorf("status %d: errors.Is(ErrUnauthorized) = %t, want %t", status, got, want)
		}
		wrapped := fmt.Errorf("radarr health: %w", err)
		if got := errors.Is(wrapped, ErrUnauthorized); got != want {
			t.Errorf("status %d wrapped: errors.Is(ErrUnauthorized) = %t, want %t", status, got, want)
		}
	}
}

func TestUnauthorizedResponseMatchesSentinel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	err = c.GetJSON(context.Background(), "/api/v3/health", nil, nil)
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("errors.Is(err, ErrUnauthorized) = false for a 401: %v", err)
	}
}

func TestValidationBodyKeepsOnlyPropertyAndMessage(t *testing.T) {
	body := `[{"propertyName":"Password","errorMessage":"Bad","attemptedValue":"` + secret + `","severity":"error"},` +
		`{"propertyName":"Host","errorMessage":"Unreachable","attemptedValue":"nas"}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	err = c.PostJSON(context.Background(), "/api/v3/downloadclient", map[string]string{"a": "b"}, nil)
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	want := []ValidationError{{PropertyName: "Password", ErrorMessage: "Bad"}, {PropertyName: "Host", ErrorMessage: "Unreachable"}}
	if len(ae.Validation) != len(want) {
		t.Fatalf("Validation = %+v, want %+v", ae.Validation, want)
	}
	for i := range want {
		if ae.Validation[i] != want[i] {
			t.Errorf("Validation[%d] = %+v, want %+v", i, ae.Validation[i], want[i])
		}
	}
	if ae.Body != "Password: Bad; Host: Unreachable" {
		t.Errorf("Body = %q", ae.Body)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(ae.Body, secret) || strings.Contains(ae.Body, "nas") {
		t.Fatalf("attemptedValue leaked: %v", err)
	}
}

func TestParseValidationRejectsOtherShapes(t *testing.T) {
	for name, raw := range map[string]string{
		"empty array":     `[]`,
		"object":          `{"message":"nope"}`,
		"array of string": `["a"]`,
		"missing fields":  `[{"severity":"error"}]`,
		"not json":        `oops`,
	} {
		t.Run(name, func(t *testing.T) {
			if v, ok := parseValidation([]byte(raw)); ok {
				t.Fatalf("parseValidation(%s) = %+v, true; want false", raw, v)
			}
		})
	}
}

func TestNonValidationBodyIsKept(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "plain failure", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, _ := New(srv.URL)
	err := c.GetJSON(context.Background(), "/x", nil, nil)
	var ae *APIError
	if !errors.As(err, &ae) || !strings.Contains(ae.Body, "plain failure") || ae.Validation != nil {
		t.Fatalf("expected the plain body and no Validation, got %+v", ae)
	}
}
