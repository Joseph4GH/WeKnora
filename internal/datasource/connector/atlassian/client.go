package atlassian

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/datasource"
)

const (
	maxJSONResponseBytes int64 = 20 << 20
	requestAttempts            = 4
	maxRetryDelay              = 30 * time.Second
	maxErrorRunes              = 500
)

type apiError struct {
	endpoint string
	status   int
	excerpt  string
}

func (e *apiError) Error() string {
	if e.excerpt == "" {
		return fmt.Sprintf("atlassian API %s: status %d", e.endpoint, e.status)
	}
	return fmt.Sprintf("atlassian API %s: status %d body=%q", e.endpoint, e.status, e.excerpt)
}

func (e *apiError) retryable() bool {
	return e.status == http.StatusTooManyRequests || e.status >= 500
}

type client struct {
	cfg  config
	http *http.Client
}

func newClient(cfg config) (*client, error) {
	if err := datasource.ValidateConnectorBaseURL(cfg.baseURL); err != nil {
		return nil, err
	}
	return &client{
		cfg:  cfg,
		http: datasource.NewConnectorHTTPClient(60 * time.Second),
	}, nil
}

func (c *client) authenticate(req *http.Request) {
	if c.cfg.hasEmail() {
		req.SetBasicAuth(c.cfg.email, c.cfg.pat)
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.pat)
}

// getJSON issues an authenticated GET against the configured site root and
// decodes the JSON response into output. Retries follow Retry-After on rate
// limits and back off exponentially on 5xx responses.
func (c *client) getJSON(ctx context.Context, endpoint string, output interface{}) error {
	fullURL := c.cfg.baseURL + endpoint
	for attempt := 0; attempt < requestAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return err
		}
		c.authenticate(req)
		req.Header.Set("Accept", "application/json")

		resp, err := c.http.Do(req)
		if err == nil {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
			_ = resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if int64(len(body)) > maxJSONResponseBytes {
				return fmt.Errorf("atlassian response exceeds %d MiB limit", maxJSONResponseBytes>>20)
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if output == nil {
					return nil
				}
				if err := json.Unmarshal(body, output); err != nil {
					return fmt.Errorf("decode atlassian response: %w", err)
				}
				return nil
			}
			apiErr := &apiError{
				endpoint: endpoint,
				status:   resp.StatusCode,
				excerpt:  responseExcerpt(body),
			}
			if !apiErr.retryable() || attempt == requestAttempts-1 {
				return apiErr
			}
			if err := waitRetry(ctx, resp.Header.Get("Retry-After"), attempt); err != nil {
				return err
			}
			continue
		}
		if attempt == requestAttempts-1 || ctx.Err() != nil {
			return err
		}
		if err := waitRetry(ctx, "", attempt); err != nil {
			return err
		}
	}
	return fmt.Errorf("atlassian request failed: %s", endpoint)
}

func responseExcerpt(body []byte) string {
	text := strings.TrimSpace(string(body))
	if runes := []rune(text); len(runes) > maxErrorRunes {
		text = string(runes[:maxErrorRunes])
	}
	return text
}

func waitRetry(ctx context.Context, retryAfter string, attempt int) error {
	delay := time.Duration(200*(1<<attempt)) * time.Millisecond
	if delay > maxRetryDelay {
		delay = maxRetryDelay
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && seconds > 0 {
		delay = time.Duration(seconds) * time.Second
		if delay > maxRetryDelay {
			delay = maxRetryDelay
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func isStatus(err error, statuses ...int) bool {
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		return false
	}
	for _, status := range statuses {
		if apiErr.status == status {
			return true
		}
	}
	return false
}
