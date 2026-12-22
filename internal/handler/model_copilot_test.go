package handler

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/models/copilot"
)

func TestBuildGitHubCopilotModelDTOCarriesSpecCapabilities(t *testing.T) {
	model := copilot.Model{
		ID:                 "claude-sonnet-4.5",
		Name:               "Claude Sonnet 4.5",
		Vendor:             "Anthropic",
		SupportedEndpoints: []string{"/chat/completions"},
	}
	model.Capabilities.Type = "chat"
	model.Capabilities.Limits.MaxContextWindowTokens = 200000
	model.Capabilities.Limits.MaxOutputTokens = 64000
	model.Capabilities.Supports.Vision = true
	model.Capabilities.Supports.ReasoningEffort = []string{"low", "medium", "high"}

	got := buildGitHubCopilotModelDTO(model)
	if got.ID != model.ID || got.Name != "Claude Sonnet 4.5" || got.Vendor != "Anthropic" {
		t.Fatalf("unexpected identity: %+v", got)
	}
	if got.API != api.APIOpenAICompletions {
		t.Errorf("api = %q, want chat completions", got.API)
	}
	if !got.Reasoning || got.Spec.Reasoning == nil || !*got.Spec.Reasoning {
		t.Errorf("reasoning must be declared in top-level and spec: %+v", got)
	}
	if got.ContextWindow != 200000 || got.Spec.ContextWindow != 200000 {
		t.Errorf("context window = %d / spec %d", got.ContextWindow, got.Spec.ContextWindow)
	}
	if got.MaxOutputTokens != 64000 || got.Spec.MaxOutputTokens != 64000 {
		t.Errorf("max output = %d / spec %d", got.MaxOutputTokens, got.Spec.MaxOutputTokens)
	}
	if len(got.Input) != 2 || got.Input[1] != "image" {
		t.Errorf("input = %v, want text+image", got.Input)
	}
	if got.Spec.ThinkingLevels["high"] == nil || *got.Spec.ThinkingLevels["high"] != "high" {
		t.Errorf("high thinking level missing: %v", got.Spec.ThinkingLevels["high"])
	}
	if got.Spec.ThinkingLevels["minimal"] != nil {
		t.Errorf("minimal should be disabled: %v", got.Spec.ThinkingLevels["minimal"])
	}

	responsesOnly := copilot.Model{ID: "gpt-5-codex", SupportedEndpoints: []string{"/responses"}}
	responsesOnly.Capabilities.Type = "chat"
	dto := buildGitHubCopilotModelDTO(responsesOnly)
	if dto.API != api.APIOpenAIResponses {
		t.Errorf("responses-only api = %q", dto.API)
	}
	if dto.Reasoning {
		t.Error("model without reasoning_effort must not claim reasoning")
	}
	if dto.Spec.ThinkingLevels == nil {
		t.Fatal("non-reasoning model must still carry an explicit disabled level map")
	}
	for level, value := range dto.Spec.ThinkingLevels {
		if value != nil {
			t.Errorf("thinking level %q enabled for non-reasoning model", level)
		}
	}
}
