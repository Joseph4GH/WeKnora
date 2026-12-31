package rerank

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

// A local rerank row is dispatched by Source, not by the vendor catalog, and
// speaks the Cohere-shaped endpoint of the Ollama-compatible service.
func TestOllamaRerankerSendsCohereShapeAndRanksResults(t *testing.T) {
	var gotPath string
	var gotBody ollamaRerankRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = w.Write([]byte(`{"results":[{"index":1,"relevance_score":0.9},{"index":0,"score":0.1}]}`))
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)

	r, err := NewReranker(&RerankerConfig{
		ModelName: "qwen3-reranker:0.6b",
		ModelID:   "model-1",
		Source:    types.ModelSourceLocal,
	})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	results, err := r.Rerank(context.Background(), "ping", []string{"pong", "ping pong"})
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}
	if gotPath != "/api/rerank" {
		t.Errorf("path = %q, want /api/rerank", gotPath)
	}
	if gotBody.Model != "qwen3-reranker:0.6b" || gotBody.Query != "ping" ||
		len(gotBody.Documents) != 2 || gotBody.Documents[1] != "ping pong" {
		t.Errorf("unexpected request body: %+v", gotBody)
	}
	if len(results) != 2 || results[0].Index != 1 || results[0].RelevanceScore != 0.9 ||
		results[1].Index != 0 || results[1].RelevanceScore != 0.1 {
		t.Errorf("unexpected ranked results: %+v", results)
	}
	if r.GetModelName() != "qwen3-reranker:0.6b" || r.GetModelID() != "model-1" {
		t.Errorf("unexpected model identity: %s / %s", r.GetModelName(), r.GetModelID())
	}
}

func TestOllamaRerankerFallsBackToV1Endpoint(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/api/rerank" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
			return
		}
		_, _ = w.Write([]byte(`[{"index":0,"score":0.75}]`))
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)

	r, err := NewReranker(&RerankerConfig{ModelName: "bge-reranker", Source: types.ModelSourceLocal})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	results, err := r.Rerank(context.Background(), "query", []string{"doc"})
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}
	if strings.Join(paths, ",") != "/api/rerank,/v1/rerank" {
		t.Errorf("endpoint attempts = %v", paths)
	}
	if len(results) != 1 || results[0].RelevanceScore != 0.75 || results[0].Document.Text != "doc" {
		t.Errorf("unexpected results: %+v", results)
	}
}

func TestOllamaRerankerDescribesMissingEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)

	r, err := NewReranker(&RerankerConfig{ModelName: "bge-reranker", Source: types.ModelSourceLocal})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	_, err = r.Rerank(context.Background(), "query", []string{"doc"})
	if err == nil || !strings.Contains(err.Error(), "未提供 /api/rerank 或 /v1/rerank 端点") {
		t.Fatalf("want a missing-endpoint explanation, got %v", err)
	}
}

func TestOllamaRerankerDescribesModelErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"model not found"}`))
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)

	r, err := NewReranker(&RerankerConfig{ModelName: "not-a-reranker", Source: types.ModelSourceLocal})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	_, err = r.Rerank(context.Background(), "query", []string{"doc"})
	if err == nil || !strings.Contains(err.Error(), "支持重排") || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("want an actionable model error with the raw body, got %v", err)
	}
}

func TestOllamaRerankerDescribesConnectionFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Setenv("OLLAMA_BASE_URL", server.URL)
	server.Close()

	r, err := NewReranker(&RerankerConfig{ModelName: "bge-reranker", Source: types.ModelSourceLocal})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	_, err = r.Rerank(context.Background(), "query", []string{"doc"})
	if err == nil || !strings.Contains(err.Error(), "无法连接本地服务") {
		t.Fatalf("want a connection hint, got %v", err)
	}
}

func TestOllamaRerankerRejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{name: "missing results", body: `{"detail":"oops"}`, want: "expected a results array"},
		{name: "missing index", body: `{"results":[{"score":0.5}]}`, want: "missing index"},
		{name: "missing score", body: `{"results":[{"index":0}]}`, want: "missing relevance_score or score"},
		{name: "out of range", body: `{"results":[{"index":2,"score":0.5}]}`, want: "out of range"},
		{name: "duplicate index", body: `{"results":[{"index":0,"score":0.5},{"index":0,"score":0.4}]}`, want: "duplicate index"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			t.Setenv("OLLAMA_BASE_URL", server.URL)

			r, err := NewReranker(&RerankerConfig{ModelName: "bge-reranker", Source: types.ModelSourceLocal})
			if err != nil {
				t.Fatalf("NewReranker: %v", err)
			}
			_, err = r.Rerank(context.Background(), "query", []string{"doc"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q in error, got %v", tc.want, err)
			}
		})
	}
}

func TestOllamaRerankerValidatesConfig(t *testing.T) {
	if _, err := newOllamaReranker(&RerankerConfig{Source: types.ModelSourceLocal}); err == nil ||
		!strings.Contains(err.Error(), "model name is required") {
		t.Fatalf("want a missing-model-name error, got %v", err)
	}
	t.Setenv("OLLAMA_BASE_URL", "file:///etc/passwd")
	if _, err := newOllamaReranker(&RerankerConfig{ModelName: "bge-reranker", Source: types.ModelSourceLocal}); err == nil ||
		!strings.Contains(err.Error(), "invalid OLLAMA_BASE_URL") {
		t.Fatalf("want an invalid-URL error, got %v", err)
	}
}

func TestOllamaRerankerIgnoresRowBaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"index":0,"score":0.5}]}`))
	}))
	defer server.Close()
	t.Setenv("OLLAMA_BASE_URL", server.URL)

	// A row's Base URL must never redirect a local model to another host.
	r, err := NewReranker(&RerankerConfig{
		ModelName: "bge-reranker",
		BaseURL:   "https://remote.example.com/rerank",
		Source:    types.ModelSourceLocal,
	})
	if err != nil {
		t.Fatalf("NewReranker: %v", err)
	}
	if _, err := r.Rerank(context.Background(), "query", []string{"doc"}); err != nil {
		t.Fatalf("Rerank: %v", err)
	}
}
