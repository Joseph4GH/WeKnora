package copilot

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/models/api"
)

func TestNormalizeHostAndEndpoints(t *testing.T) {
	cases := []struct {
		raw         string
		wantHost    string
		wantAPIBase string
		wantOpenAI  string
	}{
		{"", "github.com", "https://api.github.com", "https://api.githubcopilot.com"},
		{"https://github.com/", "github.com", "https://api.github.com", "https://api.githubcopilot.com"},
		{"my-company.ghe.com", "my-company.ghe.com", "https://api.my-company.ghe.com", "https://copilot-api.my-company.ghe.com"},
		{"https://copilot-api.my-company.ghe.com/", "my-company.ghe.com", "https://api.my-company.ghe.com", "https://copilot-api.my-company.ghe.com"},
		{"api.my-company.ghe.com", "my-company.ghe.com", "https://api.my-company.ghe.com", "https://copilot-api.my-company.ghe.com"},
	}
	for _, tc := range cases {
		if got := NormalizeHost(tc.raw); got != tc.wantHost {
			t.Errorf("NormalizeHost(%q) = %q, want %q", tc.raw, got, tc.wantHost)
		}
		if got := GitHubAPIBase(tc.raw); got != tc.wantAPIBase {
			t.Errorf("GitHubAPIBase(%q) = %q, want %q", tc.raw, got, tc.wantAPIBase)
		}
		if got := FallbackAPIBase(tc.raw); got != tc.wantOpenAI {
			t.Errorf("FallbackAPIBase(%q) = %q, want %q", tc.raw, got, tc.wantOpenAI)
		}
	}
}

func TestResolveTokenPrecedence(t *testing.T) {
	t.Setenv("COPILOT_GITHUB_TOKEN", "copilot-env-token")
	t.Setenv("GH_TOKEN", "gh-env-token")
	t.Setenv("GITHUB_TOKEN", "github-env-token")
	if got, err := ResolveToken(context.Background(), "pasted-token"); err != nil || got != "pasted-token" {
		t.Fatalf("ResolveToken override = %q, %v", got, err)
	}
	if got, err := ResolveToken(context.Background(), ""); err != nil || got != "copilot-env-token" {
		t.Fatalf("ResolveToken env = %q, %v", got, err)
	}
	t.Setenv("COPILOT_GITHUB_TOKEN", "")
	if got, err := ResolveToken(context.Background(), ""); err != nil || got != "gh-env-token" {
		t.Fatalf("ResolveToken GH_TOKEN fallback = %q, %v", got, err)
	}
}

func TestModelCapabilities(t *testing.T) {
	model := decodeModel(t, `{"id":"gpt-5.6-luna","name":"GPT-5.6 Luna","supported_endpoints":["/responses","ws:/responses"],
		"policy":{"state":"enabled"},
		"capabilities":{"type":"chat","limits":{"max_context_window_tokens":328000,"max_output_tokens":128000,"vision":{"supported_media_types":["image/png"]}},
		"supports":{"vision":true,"tool_calls":true,"reasoning_effort":["low","medium","high","xhigh"]}}}`)
	if !model.Visible() {
		t.Fatal("enabled chat model must be visible")
	}
	if model.API() != api.APIOpenAIResponses {
		t.Errorf("API() = %q, want responses", model.API())
	}
	if !model.SupportsVision() || len(model.Input()) != 2 || model.Input()[1] != "image" {
		t.Errorf("vision mapping wrong: %v %v", model.SupportsVision(), model.Input())
	}
	if model.ContextWindow() != 328000 || model.MaxOutputTokens() != 128000 {
		t.Errorf("limits = %d/%d", model.ContextWindow(), model.MaxOutputTokens())
	}
	levels := model.ReasoningLevels()
	if len(levels) != 4 || levels[0] != api.ReasoningLow || levels[3] != api.ReasoningXHigh {
		t.Errorf("levels = %v", levels)
	}

	completions := decodeModel(t, `{"id":"gpt-4o-mini","name":"GPT-4o mini","capabilities":{"type":"chat","limits":{"max_context_window_tokens":128000,"max_output_tokens":4096}}}`)
	if completions.API() != api.APIOpenAICompletions {
		t.Errorf("legacy model API = %q, want completions", completions.API())
	}
	if completions.DisplayName() != "GPT-4o mini" {
		t.Errorf("display name = %q", completions.DisplayName())
	}

	disabled := decodeModel(t, `{"id":"gpt-6-sol","policy":{"state":"disabled"},"capabilities":{"type":"chat"}}`)
	if disabled.Visible() {
		t.Error("disabled model must be hidden")
	}
	embedding := decodeModel(t, `{"id":"text-embedding-3-small","policy":{},"capabilities":{"type":"embedding"}}`)
	if embedding.Visible() {
		t.Error("embedding model must be hidden")
	}
}

func decodeModel(t *testing.T, raw string) Model {
	t.Helper()
	var model Model
	if err := json.Unmarshal([]byte(raw), &model); err != nil {
		t.Fatalf("decode model: %v", err)
	}
	return model
}

func TestValidateHost(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "github.com", true},
		{"github.com", "github.com", true},
		{"https://github.com/", "github.com", true},
		{"Acme.GHE.COM", "acme.ghe.com", true},
		{"https://api.acme.ghe.com", "acme.ghe.com", true},
		{"evil.example.com", "", false},
		{"github.com.evil.example", "", false},
	} {
		got, err := ValidateHost(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("ValidateHost(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("ValidateHost(%q) accepted untrusted host %q", tc.in, got)
		}
	}
}

func TestValidateEndpointURL(t *testing.T) {
	accept := []string{
		"https://api.githubcopilot.com",
		"https://api.individual.githubcopilot.com/",
		"https://api.business.githubcopilot.com",
		"https://copilot-api.acme.ghe.com",
	}
	for _, raw := range accept {
		if got, err := ValidateEndpointURL(raw); err != nil || got == "" {
			t.Errorf("ValidateEndpointURL(%q) = %q, %v; want accepted", raw, got, err)
		}
	}
	reject := []string{
		"",
		"http://api.githubcopilot.com",
		"https://evil.example.com",
		"https://api.githubcopilot.com.evil.example",
		"https://user:pass@api.githubcopilot.com",
		"https://api.githubcopilot.com?next=evil",
		"https://198.18.0.28",
	}
	for _, raw := range reject {
		if got, err := ValidateEndpointURL(raw); err == nil {
			t.Errorf("ValidateEndpointURL(%q) accepted %q", raw, got)
		}
	}
}

func TestThinkingLevelsOverride(t *testing.T) {
	model := Model{ID: "gpt-5"}
	model.Capabilities.Supports.ReasoningEffort = []string{"low", "medium", "high"}
	levels := model.ThinkingLevelsOverride()
	if levels == nil {
		t.Fatal("reasoning model returned nil thinking level override")
	}
	if p := levels["medium"]; p == nil || *p != "medium" {
		t.Errorf("medium = %v", p)
	}
	if p := levels["low"]; p == nil || *p != "low" {
		t.Errorf("low = %v", p)
	}
	if p, ok := levels["minimal"]; !ok || p != nil {
		t.Errorf("minimal should be disabled, got ok=%v value=%v", ok, p)
	}
	if p := levels["auto"]; p == nil || *p != "auto" {
		t.Errorf("auto should be enabled for reasoning models, got %v", p)
	}
	model.Capabilities.Supports.ReasoningEffort = nil
	plain := model.ThinkingLevelsOverride()
	if plain == nil || len(plain) == 0 {
		t.Fatal("non-reasoning model must explicitly disable thinking levels")
	}
	for level, value := range plain {
		if value != nil {
			t.Errorf("non-reasoning model enabled level %q = %q", level, *value)
		}
	}
}
