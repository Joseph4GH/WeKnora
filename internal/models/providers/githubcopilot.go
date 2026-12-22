// Package providers registers GitHub Copilot subscriptions accessed through
// the local GitHub Copilot CLI credential.
//
// Facts:
//   - GitHub Copilot CLI stores its GitHub OAuth token in the OS credential
//     store (macOS keychain service "github-copilot-app") after `copilot login`;
//     COPILOT_GITHUB_TOKEN / GH_TOKEN / GITHUB_TOKEN take precedence when set;
//   - GET {api}/models is the live subscription model list. It is deliberately
//     not mirrored into the static catalog: seat type (Individual, Business,
//     Enterprise), organization policy and model rollouts differ per account,
//     so the editor fetches the list from /api/v1/models/copilot/models;
//   - models that only expose /responses are stored with extra_config.api =
//     "openai-responses"; legacy and /chat/completions models use OpenAI Chat
//     Completions against the seat endpoint reported by
//     /copilot_internal/user;
//   - the credential field is optional. Leaving it empty makes every request
//     resolve the current Copilot CLI login (so token rotation is picked up);
//     a pasted token overrides it for deployments without a local login.
package providers

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/Tencent/WeKnora/internal/models/api"
	"github.com/Tencent/WeKnora/internal/models/copilot"
	"github.com/Tencent/WeKnora/internal/types"
)

//go:embed assets/github-copilot.svg
var githubCopilotIcon []byte

// GitHubCopilotID is the provider identifier stored on model rows.
const GitHubCopilotID = "github-copilot"

// GitHubCopilotBaseURL is the public Copilot API endpoint. Enterprise seats
// receive their actual endpoint from /copilot_internal/user during discovery.
const GitHubCopilotBaseURL = copilot.DefaultAPIBaseURL

// GitHubCopilotHostExtraKey is the optional extra_config key naming the GitHub
// host for enterprise data-residency seats (for example "acme.ghe.com").
const GitHubCopilotHostExtraKey = "github_host"

func newGitHubCopilotProvider() *Definition {
	return &Definition{
		ID:    GitHubCopilotID,
		Name:  "GitHub Copilot",
		Names: map[string]string{"zh-CN": "GitHub Copilot", "zh-TW": "GitHub Copilot"},
		Description: "GitHub Copilot subscription models via the GitHub Copilot CLI login " +
			"(GPT, Claude, Gemini, ...)",
		Descriptions: map[string]string{
			"zh-CN": "通过 GitHub Copilot CLI 登录凭证调用 GitHub Copilot 订阅中实际可用的模型",
			"zh-TW": "透過 GitHub Copilot CLI 登入憑證呼叫 GitHub Copilot 訂閱中實際可用的模型",
		},
		Website:      "https://github.com/features/copilot",
		Icon:         githubCopilotIcon,
		API:          api.APIOpenAICompletions,
		Order:        34,
		RequiresAuth: false,
		Auth:         AuthCopilotCLI,
		Compat: VendorCompat{OpenAICompletions: api.OpenAICompletionsCompat{
			ThinkingFormat:          api.Ptr(api.ThinkingFormatOpenAI),
			SupportsReasoningEffort: api.Ptr(true),
		}},
		URLPatterns: []string{
			"api.githubcopilot.com",
			"githubcopilot.com",
			"copilot-api.",
		},
		DefaultBaseURLs: map[types.ModelType]string{
			types.ModelTypeKnowledgeQA: GitHubCopilotBaseURL,
		},
		ModelTypes: []types.ModelType{
			types.ModelTypeKnowledgeQA,
		},
		ExtraFields: []ExtraField{{
			Key:          GitHubCopilotHostExtraKey,
			Label:        "GitHub host",
			Labels:       map[string]string{"zh-CN": "GitHub 主机", "zh-TW": "GitHub 主機"},
			Type:         "string",
			Required:     false,
			Placeholder:  "github.com (or your-company.ghe.com)",
			Placeholders: map[string]string{"zh-CN": "默认 github.com；企业数据驻留填 your-company.ghe.com", "zh-TW": "預設 github.com；企業資料駐留填 your-company.ghe.com"},
		}},
		CredentialLabels: []CredentialLabel{{
			Label:        "GitHub Token (optional)",
			Labels:       map[string]string{"zh-CN": "GitHub Token（可选）", "zh-TW": "GitHub Token（選填）"},
			Placeholder:  "Leave empty to reuse GitHub Copilot CLI login",
			Placeholders: map[string]string{"zh-CN": "留空自动复用 GitHub Copilot CLI 登录凭证", "zh-TW": "留空自動複用 GitHub Copilot CLI 登入憑證"},
			Hint: "Reuses the GitHub Copilot CLI login by default; paste a token only when the " +
				"server cannot read the local credential store.",
			Hints: map[string]string{
				"zh-CN": "默认自动读取 GitHub Copilot CLI 的登录凭证；仅当服务端无法读取本机凭证存储时再粘贴 Token。",
				"zh-TW": "預設自動讀取 GitHub Copilot CLI 的登入憑證；僅當伺服器無法讀取本機憑證儲存時再貼上 Token。",
			},
			ModelTypes: []types.ModelType{types.ModelTypeKnowledgeQA},
		}},
	}
}

// copilotAuth attaches the live Copilot CLI token (or the optional pasted
// override) and the client identity headers Copilot expects.
func copilotAuth(apiKey string) api.AuthFunc {
	override := strings.TrimSpace(apiKey)
	return func(req *http.Request, _ []byte) {
		token := override
		if token == "" {
			if resolved, err := copilot.ResolveToken(req.Context(), ""); err == nil {
				token = resolved
			}
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("X-GitHub-Api-Version", copilot.GitHubAPIVersion)
		req.Header.Set("Copilot-Integration-Id", copilot.CopilotIntegrationID)
		req.Header.Set("Editor-Version", copilot.EditorVersion)
		req.Header.Set("User-Agent", copilot.UserAgent)
	}
}
