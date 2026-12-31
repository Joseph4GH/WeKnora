package atlassian

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/datasource"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/utils"
)

// TestMain whitelists loopback for SSRF so httptest servers (127.0.0.1) are
// reachable. Production keeps the default strict SSRF policy.
func TestMain(m *testing.M) {
	_ = os.Setenv("SSRF_WHITELIST", "127.0.0.1,::1")
	utils.ResetSSRFWhitelistForTest()
	os.Exit(m.Run())
}

type fakeAtlassian struct {
	mu       sync.Mutex
	lastAuth string
}

func (f *fakeAtlassian) setAuth(header string) {
	f.mu.Lock()
	f.lastAuth = header
	f.mu.Unlock()
}

func (f *fakeAtlassian) authHeader() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastAuth
}

func (f *fakeAtlassian) server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		f.setAuth(r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/rest/api/3/myself":
			writeJSON(w, map[string]any{"accountId": "u1", "displayName": "Tester"})
		case r.URL.Path == "/wiki/rest/api/space":
			writeJSON(w, map[string]any{"results": []map[string]any{{
				"id": "10", "key": "ENG", "name": "Engineering",
				"_links": map[string]string{"webui": "/spaces/ENG"},
			}}})
		case r.URL.Path == "/wiki/rest/api/content":
			if r.URL.Query().Get("spaceKey") == "ENG" {
				writeJSON(w, map[string]any{"results": []map[string]any{
					{
						"id": "101", "type": "page", "title": "Design Doc", "status": "current",
						"version": map[string]any{"number": 2, "when": "2026-01-02T03:04:05.000Z"},
						"space":   map[string]any{"key": "ENG", "name": "Engineering"},
						"_links":  map[string]string{"webui": "/spaces/ENG/pages/101/Design+Doc"},
					},
					{
						"id": "102", "type": "page", "title": "Onboarding", "status": "current",
						"version": map[string]any{"number": 1, "when": "2026-01-01T00:00:00.000Z"},
						"space":   map[string]any{"key": "ENG", "name": "Engineering"},
						"_links":  map[string]string{"webui": "/spaces/ENG/pages/102/Onboarding"},
					},
				}})
				return
			}
			http.NotFound(w, r)
		case strings.HasPrefix(r.URL.Path, "/wiki/rest/api/content/"):
			id := strings.TrimPrefix(r.URL.Path, "/wiki/rest/api/content/")
			writeJSON(w, map[string]any{
				"id": id, "type": "page", "title": "Design Doc", "status": "current",
				"body": map[string]any{"storage": map[string]any{
					"value": `<h1>Design Doc</h1><p>Hello <strong>world</strong></p>`,
				}},
				"version": map[string]any{"number": 2, "when": "2026-01-02T03:04:05.000Z"},
				"space":   map[string]any{"key": "ENG", "name": "Engineering"},
				"_links":  map[string]string{"webui": "/spaces/ENG/pages/" + id + "/Design+Doc"},
			})
		case r.URL.Path == "/rest/api/3/project/search":
			writeJSON(w, map[string]any{
				"values": []map[string]any{{
					"id": "10000", "key": "PROJ", "name": "Project One", "projectTypeKey": "software",
				}},
				"isLast": true, "total": 1,
			})
		case r.URL.Path == "/rest/api/3/search/jql":
			jql := r.URL.Query().Get("jql")
			if strings.Contains(jql, "Bug") {
				writeJSON(w, map[string]any{"issues": []map[string]any{
					jiraIssueFixture("PROJ-7", "Login crashes", "Bug", "Open", "High"),
				}, "isLast": true})
				return
			}
			writeJSON(w, map[string]any{"issues": []map[string]any{
				jiraIssueFixture("PROJ-1", "Single sign-on", "Epic", "In Progress", "Highest"),
				jiraIssueFixture("PROJ-2", "Remember session", "Story", "To Do", "Medium"),
			}, "isLast": true})
		default:
			http.NotFound(w, r)
		}
	})
	return httptest.NewServer(mux)
}

func jiraIssueFixture(key, summary, issueType, status, priority string) map[string]any {
	return map[string]any{
		"id":  key,
		"key": key,
		"fields": map[string]any{
			"summary":   summary,
			"issuetype": map[string]any{"name": issueType},
			"status":    map[string]any{"name": status},
			"priority":  map[string]any{"name": priority},
			"assignee":  map[string]any{"displayName": "Alice"},
			"reporter":  map[string]any{"displayName": "Bob"},
			"labels":    []string{"sso", "auth"},
			"created":   "2026-01-03T10:00:00.000+0800",
			"updated":   "2026-01-04T11:30:00.000+0800",
			"description": map[string]any{
				"type": "doc",
				"content": []map[string]any{
					{
						"type": "paragraph",
						"content": []map[string]any{
							{"type": "text", "text": "Bold", "marks": []map[string]any{{"type": "strong"}}},
							{"type": "text", "text": " requirement"},
						},
					},
					{
						"type": "bulletList",
						"content": []map[string]any{{
							"type": "listItem",
							"content": []map[string]any{{
								"type":    "paragraph",
								"content": []map[string]any{{"type": "text", "text": "first point"}},
							}},
						}},
					},
				},
			},
		},
	}
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func newTestConnector(t *testing.T) (*Connector, *types.DataSourceConfig, *fakeAtlassian, func()) {
	t.Helper()
	fake := &fakeAtlassian{}
	server := fake.server(t)
	cfg := &types.DataSourceConfig{
		Type: types.ConnectorTypeAtlassian,
		Credentials: map[string]interface{}{
			"pat":      "test-pat",
			"base_url": server.URL,
		},
		Settings: map[string]interface{}{
			"base_url": server.URL,
		},
	}
	return NewConnector(), cfg, fake, server.Close
}

func TestNormalizeBaseURL(t *testing.T) {
	cases := map[string]string{
		"https://honeywell.atlassian.net":          "https://honeywell.atlassian.net",
		"https://honeywell.atlassian.net/":         "https://honeywell.atlassian.net",
		"https://honeywell.atlassian.net/wiki":     "https://honeywell.atlassian.net",
		"https://honeywell.atlassian.net/wiki/":    "https://honeywell.atlassian.net",
		"honeywell.atlassian.net":                  "https://honeywell.atlassian.net",
		"http://127.0.0.1:8080/wiki":               "http://127.0.0.1:8080",
		"https://example.atlassian.net/confluence": "https://example.atlassian.net/confluence",
	}
	for raw, want := range cases {
		got, err := normalizeBaseURL(raw)
		if err != nil {
			t.Fatalf("normalizeBaseURL(%q): %v", raw, err)
		}
		if got != want {
			t.Errorf("normalizeBaseURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestParseConfigRequiresCredentials(t *testing.T) {
	if _, err := parseConfig(&types.DataSourceConfig{}); !errors.Is(err, datasource.ErrInvalidCredentials) {
		t.Fatalf("missing base_url error = %v", err)
	}
	if _, err := parseConfig(&types.DataSourceConfig{Credentials: map[string]interface{}{"base_url": "https://team.atlassian.net"}}); !errors.Is(err, datasource.ErrInvalidCredentials) {
		t.Fatalf("missing pat error = %v", err)
	}
}

func TestParseConfigReadsSettingsOverridesAndTokenFallbacks(t *testing.T) {
	cfg, err := parseConfig(&types.DataSourceConfig{
		Type: types.ConnectorTypeAtlassian,
		Credentials: map[string]interface{}{
			"base_url": "https://credentials.atlassian.net",
			"email":    "credentials@example.com",
			"pat":      "personal-token",
		},
		Settings: map[string]interface{}{
			"base_url": "https://honeywell.atlassian.net/wiki/",
			"email":    "settings@example.com",
		},
	})
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	if cfg.baseURL != "https://honeywell.atlassian.net" {
		t.Errorf("baseURL = %q", cfg.baseURL)
	}
	if cfg.pat != "personal-token" {
		t.Errorf("pat = %q", cfg.pat)
	}
	if cfg.email != "settings@example.com" || !cfg.hasEmail() {
		t.Errorf("email = %q, hasEmail = %v", cfg.email, cfg.hasEmail())
	}

	for _, key := range []string{"api_token", "token"} {
		fallback, err := parseConfig(&types.DataSourceConfig{
			Credentials: map[string]interface{}{
				"base_url": "https://team.atlassian.net",
				key:        "fallback-token",
			},
		})
		if err != nil {
			t.Fatalf("parseConfig fallback %s: %v", key, err)
		}
		if fallback.pat != "fallback-token" {
			t.Errorf("fallback %s pat = %q", key, fallback.pat)
		}
	}
}

func TestListResourcesKeepsJiraWhenConfluenceFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/rest/api/space":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/rest/api/3/project/search":
			writeJSON(w, map[string]any{
				"values": []map[string]any{{
					"id": "10000", "key": "EWAS", "name": "EWaS", "projectTypeKey": "software",
				}},
				"isLast": true, "total": 1,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	connector := NewConnector()
	cfg := &types.DataSourceConfig{
		Type: types.ConnectorTypeAtlassian,
		Credentials: map[string]interface{}{
			"pat":      "test-pat",
			"base_url": server.URL,
		},
		Settings: map[string]interface{}{"base_url": server.URL},
	}
	root, err := connector.ListResources(context.Background(), cfg, "")
	if err != nil {
		t.Fatalf("ListResources root: %v", err)
	}
	if len(root) != 1 || root[0].ExternalID != "jira:project:EWAS" || root[0].Type != "jira_project" {
		t.Fatalf("unexpected root resources: %+v", root)
	}

	children, err := connector.ListResources(context.Background(), cfg, "jira:project:EWAS")
	if err != nil {
		t.Fatalf("ListResources project children: %v", err)
	}
	if len(children) != 2 ||
		children[0].ExternalID != "jira:project:EWAS:requirements" ||
		children[1].ExternalID != "jira:project:EWAS:defects" {
		t.Fatalf("unexpected project children: %+v", children)
	}
}

func TestResourceIDRoundTrip(t *testing.T) {
	valid := []struct {
		id   string
		kind resourceKind
	}{
		{"confluence:space:ENG", resourceConfluenceSpace},
		{"confluence:page:ENG:101", resourceConfluencePage},
		{"jira:project:PROJ", resourceJiraProject},
		{"jira:project:PROJ:requirements", resourceJiraRequirements},
		{"jira:project:PROJ:defects", resourceJiraDefects},
	}
	for _, tc := range valid {
		ref, err := parseResourceID(tc.id)
		if err != nil {
			t.Fatalf("parseResourceID(%q): %v", tc.id, err)
		}
		if ref.kind != tc.kind {
			t.Errorf("parseResourceID(%q) kind = %v, want %v", tc.id, ref.kind, tc.kind)
		}
	}
	for _, bad := range []string{"", "confluence:page:101", "confluence:page::101", "jira:project:", "jira:project:P:a:b", "other:x"} {
		if _, err := parseResourceID(bad); err == nil {
			t.Errorf("parseResourceID(%q) expected error", bad)
		}
	}
}

func TestValidateCredentialsUsesBearerAndBasic(t *testing.T) {
	connector, cfg, fake, cleanup := newTestConnector(t)
	defer cleanup()

	if err := connector.ValidateCredentials(context.Background(), cfg); err != nil {
		t.Fatalf("ValidateCredentials bearer: %v", err)
	}
	if got := fake.authHeader(); got != "Bearer test-pat" {
		t.Fatalf("Authorization = %q, want Bearer", got)
	}

	cfgWithEmail := &types.DataSourceConfig{
		Type: types.ConnectorTypeAtlassian,
		Credentials: map[string]interface{}{
			"pat":      "test-pat",
			"base_url": cfg.Credentials["base_url"],
			"email":    "user@example.com",
		},
	}
	if err := connector.ValidateCredentials(context.Background(), cfgWithEmail); err != nil {
		t.Fatalf("ValidateCredentials basic: %v", err)
	}
	if got := fake.authHeader(); !strings.HasPrefix(got, "Basic ") {
		t.Fatalf("Authorization = %q, want Basic", got)
	}
}

func TestListResourcesTree(t *testing.T) {
	connector, cfg, _, cleanup := newTestConnector(t)
	defer cleanup()
	ctx := context.Background()

	root, err := connector.ListResources(ctx, cfg, "")
	if err != nil {
		t.Fatalf("ListResources root: %v", err)
	}
	if len(root) != 2 {
		t.Fatalf("root resources = %d, want 2: %+v", len(root), root)
	}
	if root[0].ExternalID != "confluence:space:ENG" || !root[0].HasChildren || root[0].Type != "confluence_space" {
		t.Errorf("unexpected space resource: %+v", root[0])
	}
	if root[1].ExternalID != "jira:project:PROJ" || !root[1].HasChildren || root[1].Type != "jira_project" {
		t.Errorf("unexpected project resource: %+v", root[1])
	}

	pages, err := connector.ListResources(ctx, cfg, "confluence:space:ENG")
	if err != nil {
		t.Fatalf("ListResources space: %v", err)
	}
	if len(pages) != 2 || pages[0].ExternalID != "confluence:page:ENG:101" || pages[0].Type != "confluence_page" {
		t.Fatalf("unexpected pages: %+v", pages)
	}
	if pages[0].URL != cfg.Credentials["base_url"].(string)+"/spaces/ENG/pages/101/Design+Doc" {
		t.Errorf("page url = %q", pages[0].URL)
	}

	projectChildren, err := connector.ListResources(ctx, cfg, "jira:project:PROJ")
	if err != nil {
		t.Fatalf("ListResources project: %v", err)
	}
	if len(projectChildren) != 2 {
		t.Fatalf("project children = %d, want 2", len(projectChildren))
	}
	if projectChildren[0].ExternalID != "jira:project:PROJ:requirements" || projectChildren[1].ExternalID != "jira:project:PROJ:defects" {
		t.Errorf("unexpected project children: %+v", projectChildren)
	}
}

func TestFetchAllProducesMarkdownItems(t *testing.T) {
	connector, cfg, _, cleanup := newTestConnector(t)
	defer cleanup()

	selected := &types.DataSourceConfig{
		Type:        types.ConnectorTypeAtlassian,
		Credentials: cfg.Credentials,
		Settings:    cfg.Settings,
		ResourceIDs: []string{
			"confluence:page:ENG:101",
			"jira:project:PROJ:requirements",
			"jira:project:PROJ:defects",
		},
	}
	items, err := connector.FetchAll(context.Background(), selected, selected.ResourceIDs)
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(items) != 4 {
		t.Fatalf("items = %d, want 4: %+v", len(items), items)
	}
	byID := map[string]types.FetchedItem{}
	for _, item := range items {
		byID[item.ExternalID] = item
	}

	page, ok := byID["confluence:page:ENG:101"]
	if !ok {
		t.Fatalf("missing confluence page item: %+v", byID)
	}
	pageMD := string(page.Content)
	if !strings.Contains(pageMD, "Design Doc") || !strings.Contains(pageMD, "**world**") {
		t.Errorf("unexpected page markdown:\n%s", pageMD)
	}
	if page.ContentType != "text/markdown" || !strings.HasSuffix(page.FileName, ".md") {
		t.Errorf("unexpected page content metadata: type=%q file=%q", page.ContentType, page.FileName)
	}
	if page.SourceResourceID != "confluence:page:ENG:101" {
		t.Errorf("page source resource = %q", page.SourceResourceID)
	}
	if page.URL != cfg.Credentials["base_url"].(string)+"/spaces/ENG/pages/101/Design+Doc" {
		t.Errorf("page URL = %q", page.URL)
	}

	epic, ok := byID["jira:PROJ-1"]
	if !ok {
		t.Fatalf("missing Epic item: %+v", byID)
	}
	epicMD := string(epic.Content)
	for _, want := range []string{
		"# [PROJ-1] Single sign-on",
		"- **Type**: Epic",
		"- **Status**: In Progress",
		"- **Priority**: Highest",
		"- **Assignee**: Alice",
		"- **Reporter**: Bob",
		"- **Labels**: sso, auth",
		"**Bold** requirement",
		"- first point",
	} {
		if !strings.Contains(epicMD, want) {
			t.Errorf("epic markdown missing %q:\n%s", want, epicMD)
		}
	}
	if epic.SourceResourceID != "jira:project:PROJ:requirements" {
		t.Errorf("epic source resource = %q", epic.SourceResourceID)
	}

	if _, ok := byID["jira:PROJ-2"]; !ok {
		t.Errorf("missing Story item: %+v", byID)
	}
	bug, ok := byID["jira:PROJ-7"]
	if !ok {
		t.Fatalf("missing Bug item: %+v", byID)
	}
	if !strings.Contains(string(bug.Content), "- **Type**: Bug") {
		t.Errorf("bug markdown missing type:\n%s", bug.Content)
	}
	if bug.SourceResourceID != "jira:project:PROJ:defects" {
		t.Errorf("bug source resource = %q", bug.SourceResourceID)
	}
}

func TestStreamingFetchEmitsAndCheckpoints(t *testing.T) {
	connector, cfg, _, cleanup := newTestConnector(t)
	defer cleanup()

	selected := &types.DataSourceConfig{
		Type:        types.ConnectorTypeAtlassian,
		Credentials: cfg.Credentials,
		Settings:    cfg.Settings,
		ResourceIDs: []string{"confluence:page:ENG:101", "jira:project:PROJ:defects"},
	}
	handler := &recordingHandler{}
	cursor, err := connector.FetchStream(context.Background(), selected, nil, handler)
	if err != nil {
		t.Fatalf("FetchStream: %v", err)
	}
	if len(handler.items) != 2 {
		t.Fatalf("emitted %d items, want 2", len(handler.items))
	}
	if handler.checkpoints == 0 {
		t.Fatal("FetchStream did not checkpoint progress")
	}
	if cursor == nil || cursor.LastSyncTime.IsZero() {
		t.Fatalf("unexpected cursor: %+v", cursor)
	}
}

type recordingHandler struct {
	items       []types.FetchedItem
	checkpoints int
}

func (h *recordingHandler) Emit(_ context.Context, item types.FetchedItem) error {
	h.items = append(h.items, item)
	return nil
}

func (h *recordingHandler) Checkpoint(_ context.Context, _ *types.SyncCursor) error {
	h.checkpoints++
	return nil
}

func TestParseConfigProductSelection(t *testing.T) {
	credentials := func() map[string]interface{} {
		return map[string]interface{}{"pat": "test-pat", "base_url": "https://team.atlassian.net"}
	}
	cfg, err := parseConfig(&types.DataSourceConfig{Credentials: credentials()})
	if err != nil {
		t.Fatalf("default product selection: %v", err)
	}
	if !cfg.confluenceEnabled() || !cfg.jiraEnabled() {
		t.Fatalf("missing products should keep Confluence + Jira enabled: %v", cfg.products)
	}

	jiraOnly, err := parseConfig(&types.DataSourceConfig{
		Credentials: credentials(),
		Settings:    map[string]interface{}{"products": []string{"jira"}},
	})
	if err != nil {
		t.Fatalf("jira-only selection: %v", err)
	}
	if jiraOnly.confluenceEnabled() || !jiraOnly.jiraEnabled() {
		t.Fatalf("unexpected jira-only products: %v", jiraOnly.products)
	}

	confluenceOnly, err := parseConfig(&types.DataSourceConfig{
		Credentials: credentials(),
		Settings:    map[string]interface{}{"products": []interface{}{"confluence"}},
	})
	if err != nil {
		t.Fatalf("confluence-only selection: %v", err)
	}
	if !confluenceOnly.confluenceEnabled() || confluenceOnly.jiraEnabled() {
		t.Fatalf("unexpected confluence-only products: %v", confluenceOnly.products)
	}

	if _, err := parseConfig(&types.DataSourceConfig{
		Credentials: credentials(),
		Settings:    map[string]interface{}{"products": []string{}},
	}); !errors.Is(err, datasource.ErrInvalidConfig) {
		t.Fatalf("empty products error = %v", err)
	}
}

func TestProductIPPoliciesAreIndependent(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/wiki/rest/api/space":
			http.Error(w, "IP address is not listed in the IP allowlist", http.StatusForbidden)
		case "/rest/api/3/myself":
			writeJSON(w, map[string]any{"accountId": "u1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	connector := NewConnector()
	configFor := func(products ...string) *types.DataSourceConfig {
		return &types.DataSourceConfig{
			Type:        types.ConnectorTypeAtlassian,
			Credentials: map[string]interface{}{"pat": "test-pat", "base_url": server.URL},
			Settings: map[string]interface{}{
				"base_url": server.URL,
				"products": products,
			},
		}
	}
	resetPaths := func() []string {
		mu.Lock()
		defer mu.Unlock()
		seen := append([]string(nil), paths...)
		paths = nil
		return seen
	}

	if err := connector.ValidateCredentials(context.Background(), configFor("jira")); err != nil {
		t.Fatalf("jira-only validation must not depend on the Confluence allowlist: %v", err)
	}
	seen := resetPaths()
	if !strings.Contains(strings.Join(seen, ","), "/rest/api/3/myself") ||
		strings.Contains(strings.Join(seen, ","), "/wiki/rest/api/space") {
		t.Fatalf("jira-only validation called unexpected paths: %v", seen)
	}

	err := connector.ValidateCredentials(context.Background(), configFor("confluence"))
	if err == nil || !strings.Contains(err.Error(), "confluence connection failed") ||
		strings.Contains(err.Error(), "jira connection failed") {
		t.Fatalf("confluence-only validation error = %v", err)
	}
	seen = resetPaths()
	if strings.Contains(strings.Join(seen, ","), "/rest/api/3/myself") {
		t.Fatalf("confluence-only validation must not call Jira: %v", seen)
	}

	// Both checks still run independently; Confluence's IP policy failure does
	// not short-circuit the Jira check.
	err = connector.ValidateCredentials(context.Background(), configFor("confluence", "jira"))
	if err == nil || !strings.Contains(err.Error(), "confluence connection failed") ||
		strings.Contains(err.Error(), "jira connection failed") {
		t.Fatalf("both-products validation error = %v", err)
	}
	seen = resetPaths()
	joined := strings.Join(seen, ",")
	if !strings.Contains(joined, "/wiki/rest/api/space") || !strings.Contains(joined, "/rest/api/3/myself") {
		t.Fatalf("both products must be checked independently: %v", seen)
	}
}

func TestListResourcesHonorsProductSelectionAndJQL(t *testing.T) {
	var mu sync.Mutex
	var paths, jqls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/wiki/rest/api/space":
			writeJSON(w, map[string]any{"results": []map[string]any{{
				"id": "10", "key": "ENG", "name": "Engineering",
			}}})
		case "/rest/api/3/project/search":
			writeJSON(w, map[string]any{"values": []map[string]any{
				{"id": "1", "key": "PROJ", "name": "Project One"},
				{"id": "2", "key": "OTHER", "name": "Other Project"},
			}, "isLast": true, "total": 2})
		case "/rest/api/3/search/jql":
			jql := r.URL.Query().Get("jql")
			mu.Lock()
			jqls = append(jqls, jql)
			mu.Unlock()
			writeJSON(w, map[string]any{
				"issues": []map[string]any{jiraIssueFixture("PROJ-1", "Scoped issue", "Story", "Open", "Low")},
				"isLast": true,
			})
		case "/wiki/rest/api/content":
			writeJSON(w, map[string]any{"results": []map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	connector := NewConnector()
	configFor := func(products []string, jql string) *types.DataSourceConfig {
		settings := map[string]interface{}{"base_url": server.URL, "products": products}
		if jql != "" {
			settings["jql"] = jql
		}
		return &types.DataSourceConfig{
			Type:        types.ConnectorTypeAtlassian,
			Credentials: map[string]interface{}{"pat": "test-pat", "base_url": server.URL},
			Settings:    settings,
		}
	}

	// Jira-only with a JQL scope: only matching projects are listed, no
	// Confluence request is made, and the scope is sent to the Jira search API.
	root, err := connector.ListResources(context.Background(), configFor([]string{"jira"}, "project = PROJ"), "")
	if err != nil {
		t.Fatalf("jira-only ListResources: %v", err)
	}
	if len(root) != 1 || root[0].ExternalID != "jira:project:PROJ" {
		t.Fatalf("JQL-scoped root resources = %+v", root)
	}
	mu.Lock()
	seen := append([]string(nil), paths...)
	seenJQL := append([]string(nil), jqls...)
	paths, jqls = nil, nil
	mu.Unlock()
	if strings.Contains(strings.Join(seen, ","), "/wiki/") {
		t.Fatalf("jira-only listing called Confluence: %v", seen)
	}
	if len(seenJQL) != 1 || !strings.Contains(seenJQL[0], "project = PROJ") {
		t.Fatalf("JQL scope not applied to Jira search: %v", seenJQL)
	}

	// Confluence-only: Jira listing and Jira child expansion stay untouched.
	cfg := configFor([]string{"confluence"}, "")
	root, err = connector.ListResources(context.Background(), cfg, "")
	if err != nil {
		t.Fatalf("confluence-only ListResources: %v", err)
	}
	if len(root) != 1 || root[0].ExternalID != "confluence:space:ENG" {
		t.Fatalf("confluence-only root resources = %+v", root)
	}
	children, err := connector.ListResources(context.Background(), cfg, "jira:project:PROJ")
	if err != nil || len(children) != 0 {
		t.Fatalf("disabled Jira children = %+v, err = %v", children, err)
	}
	mu.Lock()
	seen = append([]string(nil), paths...)
	mu.Unlock()
	for _, path := range seen {
		if strings.HasPrefix(path, "/rest/api/3/") {
			t.Fatalf("confluence-only listing called Jira: %v", seen)
		}
	}

	// No JQL keeps the full Jira project list.
	root, err = connector.ListResources(context.Background(), configFor([]string{"jira"}, ""), "")
	if err != nil {
		t.Fatalf("unscoped jira ListResources: %v", err)
	}
	if len(root) != 2 {
		t.Fatalf("unscoped root resources = %+v", root)
	}
}

func TestJiraSearchJQLCombinesScope(t *testing.T) {
	got := jiraSearchJQL("PROJ", resourceJiraRequirements, "status != Done ORDER BY updated DESC")
	want := `project = "PROJ" AND issuetype in (Epic, Story) AND (status != Done) ORDER BY updated ASC`
	if got != want {
		t.Fatalf("jiraSearchJQL = %q, want %q", got, want)
	}
	if got := jiraSearchJQL("PROJ", resourceJiraDefects, ""); got != jqlForProject("PROJ", resourceJiraDefects) {
		t.Fatalf("empty scope must keep the default project JQL: %q", got)
	}
}

func TestFetchAllSkipsUnselectedProduct(t *testing.T) {
	connector, cfg, _, cleanup := newTestConnector(t)
	defer cleanup()
	selected := &types.DataSourceConfig{
		Type:        types.ConnectorTypeAtlassian,
		Credentials: cfg.Credentials,
		Settings: map[string]interface{}{
			"base_url": cfg.Settings["base_url"],
			"products": []string{"jira"},
		},
		ResourceIDs: []string{
			"confluence:page:ENG:101",
			"jira:project:PROJ:requirements",
		},
	}
	items, err := connector.FetchAll(context.Background(), selected, selected.ResourceIDs)
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 Jira issues: %+v", len(items), items)
	}
	for _, item := range items {
		if item.Metadata["source"] != "jira" {
			t.Fatalf("unselected Confluence resource was synced: %+v", item)
		}
	}
}
