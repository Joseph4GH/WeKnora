// Package copilot integrates GitHub Copilot subscriptions through the login
// state kept by GitHub Copilot CLI.
//
// Copilot CLI (`copilot login`) stores a GitHub OAuth token in the system
// credential store (macOS keychain service "github-copilot-app") and reads the
// same token from COPILOT_GITHUB_TOKEN / GH_TOKEN / GITHUB_TOKEN when present.
// The token can be used directly by GitHub's Copilot API:
//   - GET https://api.github.com/copilot_internal/user (or api.<ghe-host>)
//     reports subscription status and the seat-specific API endpoint;
//   - GET {endpoints.api}/models lists the models available to that seat;
//   - POST {endpoints.api}/chat/completions (or /responses) serves chat.
//
// Sample request shape follows OpenCode's github-copilot integration: the
// GitHub token is sent as a bearer token, `X-GitHub-Api-Version` identifies the
// stable Copilot API surface, and `Copilot-Integration-Id` identifies the
// client. The available model list is fetched per request so an enterprise
// subscription's policy (enabled/disabled models, seat type) is honoured
// instead of maintaining a static catalog.
package copilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/models/api"
	secutils "github.com/Tencent/WeKnora/internal/utils"
)

const (
	// KeychainService is the macOS Keychain generic-password service used by
	// GitHub Copilot CLI to store the OAuth token.
	KeychainService = "github-copilot-app"
	// DefaultHost is the public GitHub host.
	DefaultHost = "github.com"
	// DefaultAPIBaseURL is the public Copilot API fallback endpoint.
	DefaultAPIBaseURL = "https://api.githubcopilot.com"
	// UserAgent identifies this client to the Copilot API.
	UserAgent = "GitHubCopilotChat/0.26.7"
	// GitHubAPIVersion pins the GitHub/Copilot REST API version used by
	// GitHub Copilot CLI and OpenCode.
	GitHubAPIVersion = "2025-05-01"
	// CopilotIntegrationID identifies the chat surface to the Copilot API.
	CopilotIntegrationID = "vscode-chat"
	// EditorVersion reports the editor capability level requested from the
	// Copilot API.
	EditorVersion = "vscode/1.104.0"

	maxResponseBytes = 4 << 20
)

var tokenEnvVars = []string{"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"}

// Account is the non-secret subscription identity returned by /copilot_internal/user.
type Account struct {
	Login string `json:"login,omitempty"`
	Plan  string `json:"plan,omitempty"`
}

// Result is the live GitHub Copilot subscription catalog.
type Result struct {
	Account Account
	BaseURL string
	Models  []Model
}

// UserInfo is the subset of /copilot_internal/user used by this integration.
type UserInfo struct {
	Login               string `json:"login"`
	CopilotPlan         string `json:"copilot_plan"`
	ChatEnabled         *bool  `json:"chat_enabled"`
	CanSignUpForLimited bool   `json:"can_signup_for_limited"`
	Endpoints           struct {
		API string `json:"api"`
	} `json:"endpoints"`
}

// Model is one entry from GET {api}/models.
type Model struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Vendor             string   `json:"vendor"`
	SupportedEndpoints []string `json:"supported_endpoints"`
	Policy             *struct {
		State string `json:"state"`
	} `json:"policy"`
	Capabilities struct {
		Type   string `json:"type"`
		Limits struct {
			MaxContextWindowTokens int             `json:"max_context_window_tokens"`
			MaxOutputTokens        int             `json:"max_output_tokens"`
			MaxPromptTokens        int             `json:"max_prompt_tokens"`
			Vision                 json.RawMessage `json:"vision"`
		} `json:"limits"`
		Supports struct {
			Vision          bool     `json:"vision"`
			ToolCalls       bool     `json:"tool_calls"`
			ReasoningEffort []string `json:"reasoning_effort"`
		} `json:"supports"`
	} `json:"capabilities"`
}

// DisplayName returns the human-readable model label.
func (m Model) DisplayName() string {
	if strings.TrimSpace(m.Name) != "" {
		return strings.TrimSpace(m.Name)
	}
	return strings.TrimSpace(m.ID)
}

// SupportsVision reports whether the model accepts image input.
func (m Model) SupportsVision() bool {
	if m.Capabilities.Supports.Vision {
		return true
	}
	raw := bytes.TrimSpace(m.Capabilities.Limits.Vision)
	return len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
}

// Input returns the WeKnora input modalities for the model.
func (m Model) Input() []string {
	if m.SupportsVision() {
		return []string{"text", "image"}
	}
	return []string{"text"}
}

// ContextWindow returns the effective context window in tokens.
func (m Model) ContextWindow() int {
	if m.Capabilities.Limits.MaxContextWindowTokens > 0 {
		return m.Capabilities.Limits.MaxContextWindowTokens
	}
	return m.Capabilities.Limits.MaxPromptTokens
}

// MaxOutputTokens returns the model's output token cap.
func (m Model) MaxOutputTokens() int {
	return m.Capabilities.Limits.MaxOutputTokens
}

// ReasoningLevels maps the Copilot reasoning-effort vocabulary onto WeKnora's.
func (m Model) ReasoningLevels() []api.ReasoningEffort {
	levels := make([]api.ReasoningEffort, 0, len(m.Capabilities.Supports.ReasoningEffort))
	seen := map[api.ReasoningEffort]bool{}
	for _, raw := range m.Capabilities.Supports.ReasoningEffort {
		level, ok := api.ParseReasoningEffort(strings.ToLower(strings.TrimSpace(raw)))
		if !ok || seen[level] {
			continue
		}
		seen[level] = true
		levels = append(levels, level)
	}
	return levels
}

// ThinkingLevelsOverride maps the Copilot reasoning-effort vocabulary onto a
// WeKnora per-row thinking level map. Levels the subscription does not report
// are disabled explicitly so the picker never offers an unsupported rung.
func (m Model) ThinkingLevelsOverride() map[string]*string {
	override := make(map[string]*string, len(api.AllReasoningEfforts))
	for _, level := range api.AllReasoningEfforts {
		override[string(level)] = nil
	}
	if len(m.Capabilities.Supports.ReasoningEffort) == 0 {
		// Explicit all-nil map disables every level instead of inheriting the
		// "every level supported" default for an uncatalogued model.
		return override
	}
	for _, raw := range m.Capabilities.Supports.ReasoningEffort {
		normalized := strings.ToLower(strings.TrimSpace(raw))
		level, ok := api.ParseReasoningEffort(normalized)
		if !ok || level == "" {
			continue
		}
		value := normalized
		override[string(level)] = &value
	}
	// "auto" is WeKnora's boolean thinking switch: it asks for the provider
	// default without sending a graded effort, which every reasoning model
	// served by Copilot accepts.
	if auto, ok := override[string(api.ReasoningAuto)]; ok && auto == nil {
		value := string(api.ReasoningAuto)
		override[string(api.ReasoningAuto)] = &value
	}
	return override
}

// API selects the wire protocol from the model's supported endpoints. Legacy
// models that omit supported_endpoints speak Chat Completions.
func (m Model) API() api.API {
	hasResponses, hasChat := false, false
	for _, endpoint := range m.SupportedEndpoints {
		switch strings.TrimSpace(endpoint) {
		case "/chat/completions":
			hasChat = true
		case "/responses":
			hasResponses = true
		}
	}
	if hasChat || !hasResponses {
		return api.APIOpenAICompletions
	}
	return api.APIOpenAIResponses
}

// Visible reports whether a model is usable in the chat picker for this seat.
func (m Model) Visible() bool {
	if strings.TrimSpace(m.ID) == "" {
		return false
	}
	if m.Capabilities.Type != "" && m.Capabilities.Type != "chat" {
		return false
	}
	if m.Policy != nil && strings.EqualFold(strings.TrimSpace(m.Policy.State), "disabled") {
		return false
	}
	return true
}

// ResolveToken returns the GitHub token to use against Copilot APIs. An
// explicit override (pasted in the model editor) wins, then the same env vars
// Copilot CLI honours, then the token stored by `copilot login` in the macOS
// keychain.
func ResolveToken(ctx context.Context, override string) (string, error) {
	if token := strings.TrimSpace(override); token != "" {
		return token, nil
	}
	for _, key := range tokenEnvVars {
		if token := strings.TrimSpace(os.Getenv(key)); token != "" {
			return token, nil
		}
	}
	if token, err := tokenFromKeychain(ctx); err == nil && token != "" {
		return token, nil
	}
	return "", errors.New(
		`GitHub Copilot CLI credential not found: run "copilot login" first, ` +
			`set COPILOT_GITHUB_TOKEN, or paste a GitHub Copilot token in the API Key field`,
	)
}

func tokenFromKeychain(ctx context.Context) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("keychain lookup is only available on macOS")
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(lookupCtx, "security", "find-generic-password", "-s", KeychainService, "-w").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// NormalizeHost turns an optional enterprise host input into a bare hostname.
func NormalizeHost(raw string) string {
	host := strings.TrimSpace(raw)
	if host == "" {
		return DefaultHost
	}
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	host = strings.TrimPrefix(host, "copilot-api.")
	host = strings.TrimPrefix(host, "api.")
	if host == "" {
		return DefaultHost
	}
	return host
}

func isPublicGitHubHost(host string) bool {
	return host == "" || strings.EqualFold(host, DefaultHost)
}

// ValidateHost accepts the public GitHub host and GitHub Enterprise Cloud
// data-residency hosts (*.ghe.com). Restricting discovery to these hosts keeps
// the local Copilot CLI credential or a pasted token from being sent to an
// arbitrary endpoint through the model editor.
func ValidateHost(raw string) (string, error) {
	host := NormalizeHost(raw)
	if strings.EqualFold(host, DefaultHost) || strings.HasSuffix(host, ".ghe.com") {
		return host, nil
	}
	if strings.EqualFold(host, "github.com") || strings.HasSuffix(host, ".github.com") {
		return host, nil
	}
	return "", fmt.Errorf("unsupported GitHub host %q: use github.com or a <tenant>.ghe.com host", strings.TrimSpace(raw))
}

// GitHubAPIBase returns the GitHub REST base for a host.
func GitHubAPIBase(host string) string {
	host = NormalizeHost(host)
	if isPublicGitHubHost(host) {
		return "https://api.github.com"
	}
	return "https://api." + host
}

// FallbackAPIBase returns the Copilot API base when /copilot_internal/user did
// not report a seat-specific endpoints.api.
func FallbackAPIBase(host string) string {
	host = NormalizeHost(host)
	if isPublicGitHubHost(host) {
		return DefaultAPIBaseURL
	}
	return "https://copilot-api." + host
}

// Discover resolves the GitHub token, checks the subscription, and fetches the
// models currently available on the seat's Copilot API endpoint.
func Discover(ctx context.Context, tokenOverride, host string) (*Result, error) {
	token, err := ResolveToken(ctx, tokenOverride)
	if err != nil {
		return nil, err
	}
	host, err = ValidateHost(host)
	if err != nil {
		return nil, err
	}
	user, err := fetchUser(ctx, token, GitHubAPIBase(host)+"/copilot_internal/user")
	if err != nil {
		return nil, err
	}
	if user.ChatEnabled != nil && !*user.ChatEnabled {
		if user.CanSignUpForLimited {
			return nil, errors.New("this GitHub account is not signed up for GitHub Copilot; sign up or ask an organization admin to assign a Copilot seat")
		}
		return nil, errors.New("this GitHub account does not have GitHub Copilot access; an active Copilot subscription or organization-assigned seat is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(user.Endpoints.API), "/")
	if baseURL == "" {
		baseURL = FallbackAPIBase(host)
	} else {
		baseURL, err = ValidateEndpointURL(baseURL)
		if err != nil {
			return nil, fmt.Errorf("GitHub Copilot returned an unsafe API endpoint: %w", err)
		}
	}
	models, err := fetchModels(ctx, token, baseURL+"/models")
	if err != nil {
		return nil, err
	}
	visible := make([]Model, 0, len(models))
	for _, model := range models {
		if model.Visible() {
			visible = append(visible, model)
		}
	}
	if len(visible) == 0 {
		return nil, errors.New("GitHub Copilot subscription returned no available chat models")
	}
	return &Result{
		Account: Account{Login: user.Login, Plan: user.CopilotPlan},
		BaseURL: baseURL,
		Models:  visible,
	}, nil
}

// ValidateEndpointURL checks the seat-specific API endpoint reported by
// /copilot_internal/user before a credential is sent to it. Only HTTPS URLs on
// GitHub-controlled Copilot hosts are accepted: the SSRF policy exempts these
// hosts' DNS answers from the fake-IP block, so the host allowlist is the
// boundary that keeps the Copilot token from being forwarded anywhere else.
func ValidateEndpointURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("empty GitHub Copilot API endpoint")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid GitHub Copilot API endpoint: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" {
		return "", fmt.Errorf("GitHub Copilot API endpoint %q must use https", raw)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("GitHub Copilot API endpoint %q must not carry credentials, query or fragment", raw)
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host != "githubcopilot.com" && !strings.HasSuffix(host, ".githubcopilot.com") &&
		!strings.HasSuffix(host, ".ghe.com") {
		return "", fmt.Errorf("unsupported GitHub Copilot API endpoint host %q", parsed.Hostname())
	}
	return trimmed, nil
}

func fetchUser(ctx context.Context, token, url string) (*UserInfo, error) {
	body, err := getJSON(ctx, url, token)
	if err != nil {
		return nil, err
	}
	var user UserInfo
	if err := json.Unmarshal(body, &user); err != nil {
		return nil, fmt.Errorf("decode GitHub Copilot user info: %w", err)
	}
	return &user, nil
}

func fetchModels(ctx context.Context, token, url string) ([]Model, error) {
	body, err := getJSON(ctx, url, token)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []Model `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode GitHub Copilot models: %w", err)
	}
	return payload.Data, nil
}

// copilotHTTPClient only talks to GitHub-controlled Copilot hosts (enforced by
// ValidateHost / ValidateEndpointURL). It keeps the SSRF-safe transport so
// redirects and dial-time DNS answers stay validated, while ProxyFromEnvironment
// lets deployments that reach GitHub through an explicit HTTP proxy work too.
var copilotHTTPClient = secutils.NewSSRFSafeHTTPClientWithTransport(
	secutils.SSRFSafeHTTPClientConfig{Timeout: 20 * time.Second, MaxRedirects: 5},
	&http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         secutils.SSRFSafeDialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     90 * time.Second,
		MaxIdleConnsPerHost: 5,
	},
)

func getJSON(ctx context.Context, url, token string) ([]byte, error) {
	if err := secutils.ValidateURLForSSRF(url); err != nil {
		return nil, fmt.Errorf("GitHub Copilot endpoint rejected: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("X-GitHub-Api-Version", GitHubAPIVersion)
	req.Header.Set("Copilot-Integration-Id", CopilotIntegrationID)
	req.Header.Set("Editor-Version", EditorVersion)

	resp, err := copilotHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request GitHub Copilot API: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read GitHub Copilot response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub Copilot API returned HTTP %d: %s", resp.StatusCode, upstreamError(body))
	}
	return body, nil
}

func upstreamError(body []byte) string {
	var payload struct {
		Message string `json:"message"`
		Error   any    `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		if payload.Message != "" {
			return payload.Message
		}
		if payload.Error != nil {
			switch v := payload.Error.(type) {
			case string:
				if v != "" {
					return v
				}
			case map[string]any:
				if msg, ok := v["message"].(string); ok && msg != "" {
					return msg
				}
			}
		}
	}
	text := strings.TrimSpace(string(body))
	if len(text) > 300 {
		text = text[:300]
	}
	if text == "" {
		return "empty response"
	}
	return text
}
