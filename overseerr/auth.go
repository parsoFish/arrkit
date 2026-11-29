package overseerr

import (
	"context"
	"errors"
	"fmt"
)

// AuthChecker verifies the API key. It is separate from Client so that
// existing Client implementations keep compiling.
type AuthChecker interface {
	// CheckAuth returns nil when Overseerr accepts the API key. A rejected
	// key matches httpx.ErrUnauthorized through errors.Is.
	CheckAuth(ctx context.Context) error
}

var (
	_ AuthChecker = (*HTTPClient)(nil)
	_ AuthChecker = (*Fake)(nil)
)

// CheckAuth calls GET /api/v1/auth/me with the API key. Status uses
// /status and /settings/public, which answer without a key, so it cannot
// tell a bad key from a good one; this call can. The answer must name a user
// (a non-zero id), so a proxy's 200 login page is not taken for success.
func (c *HTTPClient) CheckAuth(ctx context.Context) error {
	var me struct {
		ID int64 `json:"id"`
	}
	if err := c.h.GetJSON(ctx, apiBase+"/auth/me", nil, &me); err != nil {
		return fmt.Errorf("overseerr auth check: %w", err)
	}
	if me.ID <= 0 {
		return errors.New("overseerr auth check: /api/v1/auth/me named no user")
	}
	return nil
}

// CheckAuth records the call and returns Err, or else AuthErr.
func (f *Fake) CheckAuth(context.Context) error {
	if err := f.record("CheckAuth()"); err != nil {
		return err
	}
	return f.AuthErr
}
