// Package plex is a typed client for the Plex Media Server API.
package plex

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// Identity is Plex's server identity, available without authentication.
// Claimed is false for a server nobody has signed in to yet.
type Identity struct {
	MachineIdentifier string `json:"machineIdentifier"`
	Version           string `json:"version"`
	Claimed           bool   `json:"claimed"`
}

// looseBool decodes Plex's claimed attribute, which arrives as a JSON
// boolean, a number or a quoted "0"/"1" depending on the server version.
// null decodes as false.
type looseBool bool

func (b *looseBool) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true", "1", `"1"`, `"true"`:
		*b = true
	case "false", "0", `"0"`, `"false"`, "null":
		*b = false
	default:
		return fmt.Errorf("plex: decode boolean %q", data)
	}
	return nil
}

// Library is a Plex library section (e.g. "Movies", "TV Shows").
type Library struct {
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	Type      string    `json:"type"`
	ScannedAt time.Time `json:"scannedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Item is a piece of media returned by a library's recently-added listing.
type Item struct {
	RatingKey  string    `json:"ratingKey"`
	Title      string    `json:"title"`
	Type       string    `json:"type"`
	AddedAt    time.Time `json:"addedAt"`
	LibraryKey string    `json:"libraryKey"`
}

// Client is the behaviour callers depend on.
type Client interface {
	Identity(ctx context.Context) (Identity, error)
	Libraries(ctx context.Context) ([]Library, error)
	RecentlyAdded(ctx context.Context, libraryKey string, limit int) ([]Item, error)
	RefreshLibrary(ctx context.Context, libraryKey string) error
}

// epochTime decodes a Plex epoch-seconds timestamp field (a bare JSON
// integer, e.g. scannedAt/updatedAt/addedAt) as the zero time.Time when it is
// zero or negative, instead of a spurious 1970 date.
type epochTime struct{ time.Time }

func (e *epochTime) UnmarshalJSON(data []byte) error {
	sec, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return fmt.Errorf("plex: decode epoch time %q: %w", data, err)
	}
	if sec <= 0 {
		e.Time = time.Time{}
		return nil
	}
	e.Time = time.Unix(sec, 0).UTC()
	return nil
}
