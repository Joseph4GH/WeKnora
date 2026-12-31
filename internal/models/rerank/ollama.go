package rerank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/models/api"
)

var _ api.Reranker = (*ollamaRerankClient)(nil)

const (
	// defaultOllamaBaseURL mirrors GetOllamaService in
	// internal/models/utils/ollama: local models are served from the same
	// server-side configuration for every model type.
	defaultOllamaBaseURL = "http://localhost:11434"
	ollamaRerankTimeout  = 60 * time.Second
	// Only the first slice of an error body is useful in a connection-test
	// message; a rerank service can answer with a whole HTML page.
	ollamaErrorBodyCap = 1 << 10
)

// ollamaRerankPaths are the two endpoints Ollama-compatible rerank services
// expose, in the order they are tried. Ollama itself does not serve a rerank
// API; the endpoints come from llama.cpp-compatible servers and the local
// rerank proxies that front Ollama (rerankd, tiebreak, ...). Both answer the
// Cohere shape: {model, query, documents} -> {results: [{index, score}]}.
var ollamaRerankPaths = []string{"/api/rerank", "/v1/rerank"}

// ollamaBaseURL returns the server-side Ollama service address. Like chat and
// embedding local models, the address is operator configuration
// (OLLAMA_BASE_URL), never a value from the model row's Base URL: a local row
// must not be able to redirect a request to a remote host.
func ollamaBaseURL() string {
	if raw := strings.TrimSpace(os.Getenv("OLLAMA_BASE_URL")); raw != "" {
		return strings.TrimRight(raw, "/")
	}
	return defaultOllamaBaseURL
}

// ollamaRerankError keeps the status of a failed local rerank call so the
// adapter can fall back to the second endpoint on a 404 and explain every
// other failure in terms an operator can act on.
type ollamaRerankError struct {
	status int
	err    error
}

func (e *ollamaRerankError) Error() string { return e.err.Error() }
func (e *ollamaRerankError) Unwrap() error { return e.err }

// ollamaRerankClient implements api.Reranker over a plain HTTP client. The
// shared api.Endpoint stack cannot be used here: it re-validates every URL
// with ValidateURLForSSRF, which rejects loopback hosts by design, while the
// local Ollama address is trusted server-side configuration (the same reason
// OllamaService uses its own client).
type ollamaRerankClient struct {
	baseURL string
	model   string
	client  *http.Client
}

// newOllamaReranker builds the local Ollama reranker on top of the shared
// batching / score-normalization / index-validation layer.
func newOllamaReranker(config *RerankerConfig) (Reranker, error) {
	model := strings.TrimSpace(config.ModelName)
	if model == "" {
		return nil, fmt.Errorf("ollama rerank: model name is required")
	}
	baseURL := ollamaBaseURL()
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("ollama rerank: invalid OLLAMA_BASE_URL %q", baseURL)
	}
	return &protocolReranker{
		inner: &ollamaRerankClient{
			baseURL: baseURL,
			model:   model,
			client:  &http.Client{Timeout: ollamaRerankTimeout},
		},
		settings:  api.DefaultRerank(),
		endpoint:  baseURL,
		modelName: model,
		modelID:   config.ModelID,
	}, nil
}

type ollamaRerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
}

// Rerank scores documents against the query using the first rerank endpoint
// the local service exposes. A 404 from one path means the service uses the
// other dialect, not that the model is broken.
func (c *ollamaRerankClient) Rerank(
	ctx context.Context, query string, documents []string,
) ([]api.RerankResult, error) {
	body, err := json.Marshal(ollamaRerankRequest{Model: c.model, Query: query, Documents: documents})
	if err != nil {
		return nil, fmt.Errorf("ollama rerank: marshal request: %w", err)
	}
	var lastNotFound error
	for _, path := range ollamaRerankPaths {
		out, err := c.post(ctx, path, body, len(documents))
		if err == nil {
			return out, nil
		}
		var statusErr *ollamaRerankError
		if errors.As(err, &statusErr) && statusErr.status == http.StatusNotFound {
			lastNotFound = err
			continue
		}
		return nil, describeOllamaRerankError(err, c.baseURL, c.model)
	}
	return nil, fmt.Errorf(
		"ollama rerank: %s 未提供 /api/rerank 或 /v1/rerank 端点（Ollama 官方服务不提供重排 API，请通过 OLLAMA_BASE_URL 指向兼容的重排服务）: %w",
		c.baseURL, lastNotFound,
	)
}

func (c *ollamaRerankClient) endpointURL(path string) string {
	// An operator who set OLLAMA_BASE_URL to a full endpoint must not get the
	// path appended twice (same rule as cohererank.Client.url).
	if strings.HasSuffix(c.baseURL, path) {
		return c.baseURL
	}
	return c.baseURL + path
}

func (c *ollamaRerankClient) post(
	ctx context.Context, path string, body []byte, count int,
) ([]api.RerankResult, error) {
	endpoint := c.endpointURL(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama rerank: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, &ollamaRerankError{err: err}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := api.ReadResponseCapped(resp.Body, 0)
	if err != nil {
		return nil, fmt.Errorf("ollama rerank: read response from %s: %w", endpoint, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &ollamaRerankError{
			status: resp.StatusCode,
			err:    fmt.Errorf("%s returned %d: %s", endpoint, resp.StatusCode, ollamaErrorBody(raw)),
		}
	}
	results, err := decodeOllamaRerankResults(raw, count)
	if err != nil {
		return nil, fmt.Errorf("ollama rerank: decode response from %s: %w", endpoint, err)
	}
	return results, nil
}

func ollamaErrorBody(raw []byte) string {
	body := strings.TrimSpace(string(raw))
	if len(body) > ollamaErrorBodyCap {
		body = body[:ollamaErrorBodyCap] + "..."
	}
	return body
}

type ollamaRerankResult struct {
	Index          *int     `json:"index"`
	RelevanceScore *float64 `json:"relevance_score"`
	Score          *float64 `json:"score"`
}

// decodeOllamaRerankResults accepts the documented envelope
// {"results": [...]} and the bare array some self-hosted runtimes return.
// Indices and scores are validated here rather than silently ranked as zero.
func decodeOllamaRerankResults(raw []byte, count int) ([]api.RerankResult, error) {
	trimmed := bytes.TrimSpace(raw)
	var items []ollamaRerankResult
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("decode results: %w", err)
		}
	} else {
		var decoded struct {
			Results []ollamaRerankResult `json:"results"`
		}
		if err := json.Unmarshal(trimmed, &decoded); err != nil {
			return nil, fmt.Errorf("decode results: %w", err)
		}
		if decoded.Results == nil {
			return nil, errors.New("expected a results array")
		}
		items = decoded.Results
	}
	out := make([]api.RerankResult, 0, len(items))
	seen := make([]bool, count)
	for _, item := range items {
		if item.Index == nil {
			return nil, errors.New("result is missing index")
		}
		index := *item.Index
		if index < 0 || index >= count {
			return nil, fmt.Errorf("index %d out of range for %d documents", index, count)
		}
		if seen[index] {
			return nil, fmt.Errorf("duplicate index %d", index)
		}
		seen[index] = true
		score := item.RelevanceScore
		if score == nil {
			score = item.Score
		}
		if score == nil {
			return nil, fmt.Errorf("result for index %d is missing relevance_score or score", index)
		}
		out = append(out, api.RerankResult{Index: index, Score: *score})
	}
	return out, nil
}

// describeOllamaRerankError turns a transport or HTTP failure into a short
// actionable hint, keeping the underlying error verbatim for diagnostics.
func describeOllamaRerankError(err error, baseURL, model string) error {
	var statusErr *ollamaRerankError
	if !errors.As(err, &statusErr) {
		return fmt.Errorf("ollama rerank: %w", err)
	}
	switch statusErr.status {
	case 0:
		return fmt.Errorf("ollama rerank: 无法连接本地服务 %s（请确认 Ollama 或兼容重排服务已启动、OLLAMA_BASE_URL 配置正确）: %w", baseURL, err)
	case http.StatusBadRequest:
		return fmt.Errorf("ollama rerank: 服务拒绝请求，请确认模型 %q 已下载且支持重排: %w", model, err)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("ollama rerank: 本地服务拒绝访问（%d），请检查服务鉴权配置: %w", statusErr.status, err)
	case http.StatusNotFound:
		return fmt.Errorf("ollama rerank: 本地服务未提供重排端点: %w", err)
	default:
		return fmt.Errorf("ollama rerank: 本地服务 %s 返回错误: %w", baseURL, err)
	}
}
