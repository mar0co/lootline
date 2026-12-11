package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Upstream is a small JSON client for one internal service (content or deals).
//
// Every call has a hard timeout: if a service is slow or down, the main API
// gives up quickly and degrades (for example, leaves out one homepage block)
// instead of making the whole page wait.
type Upstream struct {
	Name    string
	BaseURL string
	client  *http.Client
}

func NewUpstream(name, baseURL string, timeout time.Duration) *Upstream {
	return &Upstream{Name: name, BaseURL: baseURL, client: &http.Client{Timeout: timeout}}
}

// GetJSON GETs path and decodes the JSON response into dst (dst may be nil).
func (u *Upstream) GetJSON(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.BaseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", u.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: status %d", u.Name, path, resp.StatusCode)
	}
	if dst == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 5<<20)).Decode(dst)
}
