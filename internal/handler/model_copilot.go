package handler

import (
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/models/copilot"
	"github.com/Tencent/WeKnora/internal/models/providers"
	"github.com/Tencent/WeKnora/internal/types"
	secutils "github.com/Tencent/WeKnora/internal/utils"
	"github.com/gin-gonic/gin"
)

// DiscoverGitHubCopilotModelsRequest is the body of the live Copilot catalog endpoint.
type DiscoverGitHubCopilotModelsRequest struct {
	// ModelID lets the editor reuse the credential stored on an existing row
	// without ever receiving the secret back from the server.
	ModelID string `json:"model_id"`
	Host    string `json:"host"`
	APIKey  string `json:"api_key"`
}

// GitHubCopilotAccountDTO is the non-secret subscription identity returned by
// the live discovery endpoint.
type GitHubCopilotAccountDTO struct {
	Login string `json:"login,omitempty"`
	Plan  string `json:"plan,omitempty"`
}

// GitHubCopilotModelDTO is one live subscription model the editor can pick.
type GitHubCopilotModelDTO struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Vendor          string                `json:"vendor,omitempty"`
	API             api.API               `json:"api"`
	Input           []string              `json:"input"`
	Reasoning       bool                  `json:"reasoning"`
	ContextWindow   int                   `json:"context_window,omitempty"`
	MaxOutputTokens int                   `json:"max_output_tokens,omitempty"`
	ThinkingLevels  []api.ReasoningEffort `json:"thinking_levels"`
	// Spec carries the per-row capability override the editor stores on save,
	// so runtime capability resolution matches what Copilot reported.
	Spec types.ModelSpecOverride `json:"spec"`
}

type gitHubCopilotModelsResponse struct {
	Account GitHubCopilotAccountDTO `json:"account"`
	BaseURL string                  `json:"base_url"`
	Host    string                  `json:"host"`
	Models  []GitHubCopilotModelDTO `json:"models"`
}

func buildGitHubCopilotModelDTO(model copilot.Model) GitHubCopilotModelDTO {
	input := model.Input()
	spec := types.ModelSpecOverride{
		Input:           input,
		ContextWindow:   model.ContextWindow(),
		MaxOutputTokens: model.MaxOutputTokens(),
	}
	levels := model.ThinkingLevelsOverride()
	reasoning := len(model.ReasoningLevels()) > 0
	spec.ThinkingLevels = levels
	if reasoning {
		spec.Reasoning = api.Ptr(true)
	}
	return GitHubCopilotModelDTO{
		ID:              model.ID,
		Name:            model.DisplayName(),
		Vendor:          model.Vendor,
		API:             model.API(),
		Input:           input,
		Reasoning:       reasoning,
		ContextWindow:   spec.ContextWindow,
		MaxOutputTokens: spec.MaxOutputTokens,
		ThinkingLevels:  model.ReasoningLevels(),
		Spec:            spec,
	}
}

// DiscoverGitHubCopilotModels godoc
// @Summary      获取 GitHub Copilot 当前订阅可用模型
// @Description  使用服务器上的 GitHub Copilot CLI 登录凭证（或显式提供的 Token）查询当前订阅可用的模型与端点。模型列表由订阅实时返回，不使用静态目录。
// @Tags         模型管理
// @Accept       json
// @Produce      json
// @Param        request  body      handler.DiscoverGitHubCopilotModelsRequest  true  "{model_id?, host?, api_key?}"
// @Success      200      {object}  map[string]interface{}  "当前订阅的模型列表与账号信息"
// @Failure      400      {object}  errors.AppError         "请求参数错误或凭证不可用"
// @Security     Bearer
// @Security     ApiKeyAuth
// @Router       /models/providers/github-copilot/models [post]
func (h *ModelHandler) DiscoverGitHubCopilotModels(c *gin.Context) {
	ctx := c.Request.Context()
	var req DiscoverGitHubCopilotModelsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(errors.NewBadRequestError(err.Error()))
		return
	}

	host := strings.TrimSpace(req.Host)
	token := strings.TrimSpace(req.APIKey)
	if modelID := strings.TrimSpace(req.ModelID); modelID != "" {
		if h.service == nil {
			_ = c.Error(errors.NewBadRequestError("model service is unavailable"))
			return
		}
		stored, err := h.service.GetModelByID(ctx, modelID)
		if err != nil || stored == nil {
			_ = c.Error(errors.NewBadRequestError("model not found"))
			return
		}
		if stored.Parameters.Provider != providers.GitHubCopilotID {
			_ = c.Error(errors.NewBadRequestError("model is not a GitHub Copilot model"))
			return
		}
		if host == "" {
			host = strings.TrimSpace(stored.Parameters.ExtraConfig[providers.GitHubCopilotHostExtraKey])
		}
		if token == "" {
			token = strings.TrimSpace(stored.Parameters.APIKey)
		}
	}

	validatedHost, err := copilot.ValidateHost(host)
	if err != nil {
		_ = c.Error(errors.NewBadRequestError(err.Error()))
		return
	}

	result, err := copilot.Discover(ctx, token, validatedHost)
	if err != nil {
		// Never log the credential; the error carries only the upstream
		// message or the missing-credential hint.
		logger.Warnf(ctx, "GitHub Copilot model discovery failed for host %s: %v",
			secutils.SanitizeForLog(validatedHost), err)
		_ = c.Error(errors.NewBadRequestError(err.Error()))
		return
	}

	models := make([]GitHubCopilotModelDTO, 0, len(result.Models))
	for _, model := range result.Models {
		models = append(models, buildGitHubCopilotModelDTO(model))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gitHubCopilotModelsResponse{
			Account: GitHubCopilotAccountDTO{
				Login: result.Account.Login,
				Plan:  result.Account.Plan,
			},
			BaseURL: result.BaseURL,
			Host:    validatedHost,
			Models:  models,
		},
	})
}
