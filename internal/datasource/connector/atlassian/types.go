// Package atlassian imports Confluence pages and Jira work items (Epics, Stories
// and defects) from an Atlassian Cloud site into knowledge bases.
package atlassian

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Tencent/WeKnora/internal/datasource"
	"github.com/Tencent/WeKnora/internal/types"
)

// config holds the normalized connection parameters shared by the Confluence
// and Jira clients.
type config struct {
	// baseURL is the site root, e.g. https://honeywell.atlassian.net.
	baseURL string
	pat     string
	// email is optional. When set the PAT is sent as a Cloud API token with
	// HTTP Basic auth; otherwise it is sent as a Bearer personal access token.
	email string
	// products holds the selected Atlassian products. Connection checks,
	// resource listing and syncing never touch a product that is not selected,
	// so Confluence's IP allowlist cannot block a Jira-only integration (and
	// vice versa).
	products []string
	// jql optionally narrows the Jira projects exposed by resource listing and
	// the issues fetched during a sync.
	jql string
}

const (
	productConfluence = "confluence"
	productJira       = "jira"
)

func (c config) hasEmail() bool { return c.email != "" }

func (c config) confluenceEnabled() bool { return hasProduct(c.products, productConfluence) }

func (c config) jiraEnabled() bool { return hasProduct(c.products, productJira) }

func hasProduct(products []string, product string) bool {
	for _, p := range products {
		if p == product {
			return true
		}
	}
	return false
}

// configValue reads a non-array setting with settings taking precedence over
// credentials, matching publicConfigValue's precedence rules.
func configValue(ds *types.DataSourceConfig, name string) (interface{}, bool) {
	if ds == nil {
		return nil, false
	}
	if v, ok := ds.Settings[name]; ok {
		return v, true
	}
	if v, ok := ds.Credentials[name]; ok {
		return v, true
	}
	return nil, false
}

// productSelection reads the optional products setting. Configs created before
// this setting existed keep the original Confluence + Jira behaviour. An
// explicitly empty or unknown-only selection is rejected so an integration can
// never be saved without a product to sync.
func productSelection(ds *types.DataSourceConfig) ([]string, error) {
	raw, present := configValue(ds, "products")
	if !present || raw == nil {
		return []string{productConfluence, productJira}, nil
	}
	var values []string
	switch v := raw.(type) {
	case []string:
		values = v
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				values = append(values, s)
			}
		}
	case string:
		for _, item := range strings.Split(v, ",") {
			values = append(values, strings.TrimSpace(item))
		}
	default:
		return nil, fmt.Errorf("%w: products must be a list of Confluence or Jira", datasource.ErrInvalidConfig)
	}
	var selected []string
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		switch value {
		case productConfluence:
			if !hasProduct(selected, productConfluence) {
				selected = append(selected, productConfluence)
			}
		case productJira:
			if !hasProduct(selected, productJira) {
				selected = append(selected, productJira)
			}
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("%w: select at least one Atlassian product", datasource.ErrInvalidConfig)
	}
	return selected, nil
}

// publicConfigValue reads non-secret fields. Settings win over credentials so
// edits to the site URL or email take effect without replacing the PAT; the
// credentials map fallback keeps validate-credentials (which only receives
// credentials) working.
func publicConfigValue(ds *types.DataSourceConfig, name string) string {
	if ds == nil {
		return ""
	}
	if v, ok := ds.Settings[name].(string); ok {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	if v, ok := ds.Credentials[name].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func secretConfigValue(ds *types.DataSourceConfig, name string) string {
	if ds == nil {
		return ""
	}
	if v, ok := ds.Credentials[name].(string); ok {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	if v, ok := ds.Settings[name].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func parseConfig(ds *types.DataSourceConfig) (config, error) {
	if ds == nil {
		return config{}, datasource.ErrInvalidConfig
	}
	cfg := config{
		baseURL: publicConfigValue(ds, "base_url"),
		email:   publicConfigValue(ds, "email"),
		jql:     publicConfigValue(ds, "jql"),
	}
	products, err := productSelection(ds)
	if err != nil {
		return config{}, err
	}
	cfg.products = products
	cfg.pat = secretConfigValue(ds, "pat")
	if cfg.pat == "" {
		cfg.pat = secretConfigValue(ds, "api_token")
	}
	if cfg.pat == "" {
		cfg.pat = secretConfigValue(ds, "token")
	}
	if cfg.baseURL == "" {
		return config{}, fmt.Errorf("%w: base_url is required", datasource.ErrInvalidCredentials)
	}
	if cfg.pat == "" {
		return config{}, fmt.Errorf("%w: personal access token is required", datasource.ErrInvalidCredentials)
	}
	normalized, err := normalizeBaseURL(cfg.baseURL)
	if err != nil {
		return config{}, err
	}
	cfg.baseURL = normalized
	return cfg, nil
}

// normalizeBaseURL trims trailing slashes and a trailing /wiki so Confluence
// and Jira API paths can be appended to the same site root.
func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: base_url is required", datasource.ErrInvalidCredentials)
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Scheme == "" {
		return "", fmt.Errorf("%w: invalid base_url", datasource.ErrInvalidCredentials)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("%w: base_url must use http or https", datasource.ErrInvalidCredentials)
	}
	path := strings.TrimRight(parsed.Path, "/")
	if strings.EqualFold(path, "/wiki") {
		path = ""
	} else if strings.HasSuffix(strings.ToLower(path), "/wiki") {
		path = path[:len(path)-len("/wiki")]
	}
	parsed.Path = strings.TrimRight(path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	normalized := strings.TrimRight(parsed.String(), "/")
	if err := datasource.ValidateConnectorBaseURL(normalized); err != nil {
		return "", fmt.Errorf("%w: %v", datasource.ErrInvalidCredentials, err)
	}
	return normalized, nil
}

// Resource ID formats persisted in data_sources.resource_ids.
const (
	confluenceSpacePrefix = "confluence:space:"
	confluencePagePrefix  = "confluence:page:"
	jiraProjectPrefix     = "jira:project:"
	jiraRequirementsTail  = ":requirements"
	jiraDefectsTail       = ":defects"
)

type resourceKind uint8

const (
	resourceConfluenceSpace resourceKind = iota
	resourceConfluencePage
	resourceJiraProject
	resourceJiraRequirements
	resourceJiraDefects
)

type resourceRef struct {
	kind resourceKind
	// spaceKey, pageID or projectKey depending on kind.
	spaceKey   string
	pageID     string
	projectKey string
}

func (r resourceRef) isConfluence() bool {
	return r.kind == resourceConfluenceSpace || r.kind == resourceConfluencePage
}

func parseResourceID(id string) (resourceRef, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return resourceRef{}, fmt.Errorf("%w: empty Atlassian resource ID", datasource.ErrInvalidConfig)
	}
	switch {
	case strings.HasPrefix(id, confluenceSpacePrefix):
		key := strings.TrimSpace(strings.TrimPrefix(id, confluenceSpacePrefix))
		if key == "" || strings.Contains(key, ":") {
			return resourceRef{}, fmt.Errorf("%w: invalid Confluence space resource ID %q", datasource.ErrInvalidConfig, id)
		}
		return resourceRef{kind: resourceConfluenceSpace, spaceKey: key}, nil
	case strings.HasPrefix(id, confluencePagePrefix):
		rest := strings.TrimPrefix(id, confluencePagePrefix)
		parts := strings.Split(rest, ":")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return resourceRef{}, fmt.Errorf("%w: invalid Confluence page resource ID %q", datasource.ErrInvalidConfig, id)
		}
		return resourceRef{
			kind:     resourceConfluencePage,
			spaceKey: strings.TrimSpace(parts[0]),
			pageID:   strings.TrimSpace(parts[1]),
		}, nil
	case strings.HasPrefix(id, jiraProjectPrefix):
		rest := strings.TrimPrefix(id, jiraProjectPrefix)
		switch {
		case strings.HasSuffix(rest, jiraRequirementsTail):
			key := strings.TrimSuffix(rest, jiraRequirementsTail)
			if key == "" || strings.Contains(key, ":") {
				return resourceRef{}, fmt.Errorf("%w: invalid Jira requirement resource ID %q", datasource.ErrInvalidConfig, id)
			}
			return resourceRef{kind: resourceJiraRequirements, projectKey: key}, nil
		case strings.HasSuffix(rest, jiraDefectsTail):
			key := strings.TrimSuffix(rest, jiraDefectsTail)
			if key == "" || strings.Contains(key, ":") {
				return resourceRef{}, fmt.Errorf("%w: invalid Jira defect resource ID %q", datasource.ErrInvalidConfig, id)
			}
			return resourceRef{kind: resourceJiraDefects, projectKey: key}, nil
		default:
			key := strings.TrimSpace(rest)
			if key == "" || strings.Contains(key, ":") {
				return resourceRef{}, fmt.Errorf("%w: invalid Jira project resource ID %q", datasource.ErrInvalidConfig, id)
			}
			return resourceRef{kind: resourceJiraProject, projectKey: key}, nil
		}
	default:
		return resourceRef{}, fmt.Errorf("%w: unknown Atlassian resource ID %q", datasource.ErrInvalidConfig, id)
	}
}

func pageResourceID(spaceKey, pageID string) string {
	return confluencePagePrefix + spaceKey + ":" + pageID
}
