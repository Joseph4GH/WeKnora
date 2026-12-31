package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type rerankCheckResponse struct {
	Data struct {
		Available bool   `json:"available"`
		Message   string `json:"message"`
	} `json:"data"`
}

func runRerankCheck(t *testing.T, payload map[string]any, ollamaURL string) (*httptest.ResponseRecorder, *gin.Context) {
	t.Helper()
	if ollamaURL != "" {
		t.Setenv("OLLAMA_BASE_URL", ollamaURL)
	}
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	c.Request = httptest.NewRequest(http.MethodPost, "/initialization/rerank/check", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	(&InitializationHandler{}).CheckRerankModel(c)
	return rec, c
}

func decodeRerankCheckResponse(t *testing.T, rec *httptest.ResponseRecorder) rerankCheckResponse {
	t.Helper()
	var resp rerankCheckResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	return resp
}

// A local Ollama rerank row has no Base URL: the probe uses the server-side
// Ollama service and exercises the same adapter as production calls.
func TestCheckRerankModelAcceptsLocalOllamaWithoutBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/rerank", r.URL.Path)
		var req struct {
			Model     string   `json:"model"`
			Query     string   `json:"query"`
			Documents []string `json:"documents"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		require.Equal(t, "qwen3-reranker:0.6b", req.Model)
		require.Equal(t, "ping", req.Query)
		require.Equal(t, []string{"pong"}, req.Documents)
		_, _ = w.Write([]byte(`{"results":[{"index":0,"score":0.9}]}`))
	}))
	defer srv.Close()

	rec, c := runRerankCheck(t, map[string]any{
		"source": "local", "modelName": "qwen3-reranker:0.6b",
	}, srv.URL)
	require.Empty(t, c.Errors)
	resp := decodeRerankCheckResponse(t, rec)
	require.True(t, resp.Data.Available)
	require.Contains(t, resp.Data.Message, "重排功能正常")
}

// Remote rows keep the old requirement: an empty Base URL is a bad request.
func TestCheckRerankModelStillRequiresRemoteBaseURL(t *testing.T) {
	_, c := runRerankCheck(t, map[string]any{"modelName": "bge-reranker"}, "")
	require.NotEmpty(t, c.Errors)
	require.Contains(t, c.Errors.String(), "模型名称和Base URL不能为空")
}

func TestCheckRerankModelReportsMissingOllamaRerankEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	rec, c := runRerankCheck(t, map[string]any{
		"source": "local", "modelName": "qwen3-reranker:0.6b",
	}, srv.URL)
	require.Empty(t, c.Errors)
	resp := decodeRerankCheckResponse(t, rec)
	require.False(t, resp.Data.Available)
	require.Contains(t, resp.Data.Message, "未提供 /api/rerank 或 /v1/rerank 端点")
}
